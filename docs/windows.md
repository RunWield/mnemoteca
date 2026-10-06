# Windows startup and restricted environments

Mnemoteca runs as the current user. It does not need administrator privileges,
a service, or a listening network port. Inference and document storage are local.
The executable and ONNX Runtime DLL still need permission to execute under your
organization's application control policy. Local operation does not grant that
permission automatically.

## PowerShell says the operation was canceled by the user

If PowerShell reports `Program 'mnemoteca.exe' failed to run` with
`The operation was canceled by the user`, `ApplicationFailedException`, and
`NativeCommandFailed`, the launch failed before the CLI could handle the command.
The wording alone does not identify the security product or prove that someone
clicked Cancel. A canceled security dialog, SmartScreen, Smart App Control,
App Control for Business (WDAC), or an endpoint security product may be involved.

The published v0.3.1 Windows amd64 executable was inspected on 2026-09-14:

- No embedded Authenticode signature (PE security directory is empty).
- Manifest requests `asInvoker`, with `uiAccess="false"`.
- Static PE imports are only `KERNEL32.dll` and `msvcrt.dll`, supplied by Windows.

An absent signature alone does not diagnose a launch failure. The root command, `version`, and
`--help` do not open the database, download models, or load ONNX Runtime.

### v0.3.3 build changes

The Windows release now uses Go 1.26.8 and UCRT64 instead of the deprecated
MINGW64 environment. Release builds remove build paths and symbols with
`-trimpath -s -w` and statically link native compiler support libraries with
`-extldflags=-static`. Windows system libraries are still required; these flags
do not bundle the separately installed ONNX Runtime or models.

CI runs the Windows Go tests as well as the isolated startup/SQLite smoke test.
Tests requiring unavailable inference assets may skip. Every release remains
draft until all five platform archives and a complete `checksums.txt` are ready.
The Windows `.zip.sha256` sidecar still includes the extracted executable hash.

These are toolchain and packaging improvements, not a verified cure for the ASR
rule below. Retry `mnemoteca version` under the existing device policy; no models
are needed for this check.

### Collect evidence without changing security settings

In the same PowerShell session, locate the actual executable and inspect it:

```powershell
Get-Command mnemoteca.exe -All | Select-Object Source
$exe = (Get-Command mnemoteca.exe -CommandType Application -ErrorAction Stop).Source
Get-FileHash -LiteralPath $exe -Algorithm SHA256
Get-AuthenticodeSignature -LiteralPath $exe | Format-List Status, StatusMessage, SignerCertificate
Get-Item -LiteralPath $exe -Stream Zone.Identifier -ErrorAction SilentlyContinue
& $exe version
```

`NotSigned` confirms the lack of a signature. A `Zone.Identifier` stream means
Windows recorded the file's download origin; it does not prove why it was blocked.
New Windows releases include a `.zip.sha256` sidecar with the ZIP and extracted
executable's SHA-256 values. Hashes check artifact identity; they are not a code
signature or an automatic application-control approval. v0.3.1 has no such sidecar.

Immediately after reproducing the failure, inspect recent security events:

```powershell
Get-WinEvent -FilterHashtable @{
    LogName = 'Microsoft-Windows-CodeIntegrity/Operational'
    StartTime = (Get-Date).AddMinutes(-10)
    Id = 3077, 3089
} -ErrorAction Continue | Format-List TimeCreated, Id, Message

Get-WinEvent -FilterHashtable @{
    LogName = 'Microsoft-Windows-AppLocker/EXE and DLL'
    StartTime = (Get-Date).AddMinutes(-10)
    Id = 8004
} -ErrorAction Continue | Format-List TimeCreated, Id, Message
```

Match the file path and time to the attempted launch. Code Integrity event 3077
records an enforced block; correlated 3089 events provide signature details.
AppLocker event 8004 records an executable/DLL block. Also check Windows Security
Protection History and your endpoint security product's alerts. Missing events
do not rule out a block. If access to a log is denied, ask IT to collect it.
Review logs before sharing them because they can include unrelated applications
and local usernames. Microsoft's [App Control troubleshooting guide](https://learn.microsoft.com/en-us/windows/security/application-security/application-control/app-control-for-business/operations/appcontrol-debugging-and-troubleshooting)
explains how to interpret the policy and signature details.

### "Risky action blocked": check Defender ASR first

This wording is a clue for Defender Attack Surface Reduction (ASR), not proof
that the EXE needs a signature. ASR uses a different event log from the
CodeIntegrity and AppLocker queries above. Immediately after a failed launch:

```powershell
Get-WinEvent -FilterHashtable @{
    LogName = 'Microsoft-Windows-Windows Defender/Operational'
    Id = 1121
    StartTime = (Get-Date).AddMinutes(-15)
} -MaxEvents 5 | Format-List TimeCreated, Id, Message
```

Event 1121 records an ASR rule firing in block mode. Match the event's time and
affected executable to the attempted launch; collect its rule ID and paths.
The named process may be the parent (for example, PowerShell), so inspect the
affected file as well. Alternatively, use Event Viewer under Applications and
Services Logs > Microsoft > Windows > Windows Defender > Operational. If the
log is inaccessible, ask IT to retrieve the matching event. No matching event
does not rule out another security product. See Microsoft's
[ASR event reference](https://learn.microsoft.com/en-us/defender-endpoint/attack-surface-reduction-windows-events).

Rule `01443614-cd74-433a-b99e-2ecdc07bfc25` blocks executables that do not meet
Microsoft's prevalence, age, or trusted-list criteria. If that is the matching
rule, another Go/SQLite CLI working on the same PC does not imply Mnemoteca
will receive the same decision. Microsoft evaluates application reputation,
including new versions, individually. Its
[ASR FAQ](https://learn.microsoft.com/en-us/defender-endpoint/attack-surface-reduction-faq)
describes the administrator-managed application exclusion route. Ask IT to
review a narrowly scoped exception for the confirmed rule and executable;
do not disable ASR globally.

The reported v0.3.2 failure was confirmed on 2026-09-16 by Defender event 1121
with this exact rule ID and `mnemoteca.exe` as the affected path. PowerShell
was the parent process, not the executable that needs an exception. This is
a launch reputation decision, not evidence of a SQLite or ONNX failure.

For this confirmed case, the supported immediate remedy is an IT-managed
per-rule file exclusion through Intune endpoint security policy or Group
Policy. Provide the rule ID, actual full path returned by `Get-Command
mnemoteca.exe`, and the executable's SHA-256 from `Get-FileHash`. Ask the policy
owner to scope the exception to the affected device or approved device group
and exact executable, keeping the rule enforced elsewhere. Do not exclude
PowerShell, an entire user profile, or all of `.bin`. Because a path exclusion
also applies to replacement files at that path, IT may choose a deployment
directory writable only by administrators. After policy synchronization, retry
`mnemoteca version` and check for a new event 1121. A paid signing service is
not required for this remedy. Microsoft documents per-rule exclusions in its
[ASR FAQ](https://learn.microsoft.com/en-us/defender-endpoint/attack-surface-reduction-faq#how-do-i-configure-per-rule-exclusions).

If the organization cannot approve an exception, request Microsoft's review
through its [ASR reporting portal](https://www.microsoft.com/en-us/wdsi/support/report-exploit-guard).
This requires corporate/enterprise portal access and does not automatically
grant trust. A [prepared v0.3.2 report](windows-asr-submission.md) includes the
published executable hash and reported block details. A clean antivirus verdict
alone is not confirmation that this ASR rule will allow the file.

On 2026-09-16 we inspected the published Windows binaries for Mnemoteca v0.3.2
and [Cymbal v0.15.0](https://github.com/1broseidon/cymbal/releases/tag/v0.15.0).
Both have empty PE certificate directories (no embedded Authenticode signature).
Cymbal's [release workflow](https://github.com/1broseidon/cymbal/blob/v0.15.0/.github/workflows/release.yml)
uses Go/CGO, `-trimpath`, `-s -w`, and static external linking, without a signing
step. The shipped binaries import different Windows C runtime libraries, but
neither requires a separate compiler DLL at startup. These are comparison
findings, not evidence that changing linker flags fixes an ASR block. Verify
the actual Cymbal version and installation method on the affected PC as well.

### Resolve the confirmed block

For a managed device, give IT the executable, its SHA-256, release version,
download source, and matching block event. They can authorize it through the
organization's approved deployment mechanism or application-control rules. Rules
based on a file hash need updating for each release; use the hashes/rule tooling
appropriate to the policy (App Control's Authenticode hashes can differ from a
whole-file `Get-FileHash` digest). ONNX Runtime DLLs also need approval when ML
commands are used, including permission to load them from the configured location.

For publisher trust, use a release signed by a provider trusted by the device.
Microsoft documents [trusted RSA signing for Smart App Control](https://learn.microsoft.com/en-us/windows/apps/develop/smart-app-control/code-signing-for-smart-app-control).
A valid public signature does not override a company's explicit allowlist or
guarantee that every reputation/endpoint protection system will permit the file.

Changing PowerShell execution policy addresses scripts, not trust in this native
EXE. Running as administrator, disabling protection, or removing download-origin
metadata is not the fix for an enforced application-control block.

## Provision models for offline use

The ZIP contains the CLI. `setup` and first-use ML commands download ONNX Runtime
from GitHub and the built-in models from Hugging Face when those files are missing.
For a PC without outbound access:

1. On an approved connected **Windows amd64** staging machine, run the same
   Mnemoteca release with its default configuration and `mnemoteca setup`.
2. Transfer only `lib` and `models` from `%LOCALAPPDATA%\mnemoteca` to the same
   directory on the target, using the organization's approved transfer process.
   Do not copy the staging machine's database. Keep the full directory structure.
3. Have IT approve the native runtime and its dependencies for the target.
   If ONNX reports a missing Visual C++ runtime dependency, use the organization's
   approved Microsoft runtime package.
4. With the default configuration, `mnemoteca setup` should report all components
   installed without downloading. Then exercise `add` and `search` on the target
   to validate DLL loading, inference, and the security policy together.

The expected structure includes `lib\onnxruntime.dll`,
`models\jina-embeddings-v5-text-nano-retrieval\onnx\model.onnx`, and its
`model.onnx_data` weights file, plus the model's tokenizer and config files.
The MiniLM reranker model is needed only when reranking is enabled. Custom model paths must also be provisioned. Writable database
storage defaults to `%LOCALAPPDATA%\mnemoteca\mnemoteca.db`; set
`MNEMOTECA_DB_PATH` if IT provides another writable location.

## Maintainers: signing options

A paid signing subscription is not required to investigate or resolve a
device-specific ASR rule. Diagnose the block before choosing a signing provider.

[SignPath Foundation](https://signpath.org/) offers free code signing for
accepted open-source projects. Admission requires review; MIT licensing alone
does not guarantee acceptance. Its [conditions](https://signpath.org/terms.html)
include verifiable source-to-build provenance, executable product/version
metadata, a published signing policy, and manual release-signing approval.
The current workflow does not integrate SignPath, and the project has not
been accepted into the program. [Apply here](https://signpath.org/apply).

### Optional Azure signing integration

The release workflow supports Azure Artifact Signing (formerly Trusted Signing)
through OIDC. This service is used at release time only; users do not need Azure
accounts or a cloud connection for Mnemoteca inference. It is optional until a
signing account is configured; existing releases remain unsigned.

Create an Artifact Signing account and a **Public Trust** certificate profile,
complete identity validation, and grant the signing identity the certificate
profile signer role. Configure a GitHub OIDC federated credential that authorizes
this repository's release tag context. See the action's
[OIDC setup](https://github.com/Azure/artifact-signing-action/blob/main/docs/OIDC.md).

Set these GitHub repository Actions variables:

| Variable | Value |
| --- | --- |
| `WINDOWS_SIGNING_ENABLED` | `true` to require signing |
| `AZURE_CLIENT_ID` | Signing identity's application/client ID |
| `AZURE_TENANT_ID` | Azure tenant ID |
| `AZURE_SUBSCRIPTION_ID` | Azure subscription ID |
| `WINDOWS_SIGNING_ENDPOINT` | Account's regional signing endpoint |
| `WINDOWS_SIGNING_ACCOUNT` | Signing account name |
| `WINDOWS_SIGNING_PROFILE` | Public Trust certificate profile name |

With signing enabled, login/signing errors, an invalid signature, or a missing
timestamp stop the Windows job before upload. Packaging and checksums run after
signing. With signing disabled, the workflow explicitly reports unsigned output.
No self-signed certificate or private signing key is stored in the repository.

CI runs Windows Go tests and tests basic startup and SQLite initialization from an isolated temporary
directory with only Windows directories on `PATH` and no models. The release job
runs the same smoke test on the extracted ZIP. This catches accidental build
machine dependencies; it does not simulate a managed security policy or prove
that ONNX inference works. Test the signed release and all ML paths on a
representative restricted Windows device before claiming policy compatibility.
