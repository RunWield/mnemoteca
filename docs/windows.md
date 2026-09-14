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

Unsigned application trust is therefore a leading hypothesis for that release,
not a confirmed diagnosis of any particular PC. The root command, `version`, and
`--help` do not open the database, download models, or load ONNX Runtime.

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
`models\snowflake-arctic-embed-m-v1.5\onnx\model.onnx`, and
`models\ms-marco-MiniLM-L-6-v2\onnx\model.onnx`, plus each model's tokenizer and
config files. Custom model paths must also be provisioned. Writable database
storage defaults to `%LOCALAPPDATA%\mnemoteca\mnemoteca.db`; set
`MNEMOTECA_DB_PATH` if IT provides another writable location.

## Maintainers: enable signed Windows releases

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

CI tests basic startup and SQLite initialization from an isolated temporary
directory with only Windows directories on `PATH` and no models. The release job
runs the same smoke test on the extracted ZIP. This catches accidental build
machine dependencies; it does not simulate a managed security policy or prove
that ONNX inference works. Test the signed release and all ML paths on a
representative restricted Windows device before claiming policy compatibility.
