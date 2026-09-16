# Mnemoteca v0.3.2 ASR review request

Draft only; this report has not been submitted to Microsoft.

Use the [ASR reporting portal](https://www.microsoft.com/en-us/wdsi/support/report-exploit-guard)
referenced by Microsoft's [ASR troubleshooting guide](https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-asr).
The portal requires a corporate account with enterprise subscription access.
If unavailable to the reporter, an authorized organization administrator can
submit the review request without granting an application exception.

## Suggested report text

Please review a launch block affecting Mnemoteca v0.3.2, an MIT-licensed
open-source Go command-line application for local SQLite document storage and
local ONNX inference. The affected organization cannot grant an ASR exception.
We are seeking a review of the executable under the existing ASR policy and
guidance on any publisher-side changes needed for legitimate distribution.

This is an ASR reputation-rule block, not a reported antivirus malware verdict
or a SmartScreen warning. Defender Operational event 1121 identifies:

- Rule: 01443614-CD74-433A-B99E-2ECDC07BFC25
- Rule description: executable prevalence, age, or trusted-list criteria
- Target: mnemoteca.exe
- Parent: WindowsPowerShell/v1.0/powershell.exe
- Detection times: 2026-09-16T16:18:00.011Z and 2026-09-16T16:18:06.528Z
- Security intelligence version: 1.459.235.0
- Engine version: 1.1.26080.3
- Product version: 4.18.26080.3

The CLI fails to launch when invoked from PowerShell. Its no-argument welcome
command and version command do not download models or open the database.
The published executable is unsigned and requests normal user privileges.
Its static imports are KERNEL32.dll and msvcrt.dll. Windows CI successfully
launches the extracted release and initializes SQLite without compiler DLLs
or installed models; that test does not reproduce the organization's ASR policy.

Source: https://github.com/gandazgul/mnemoteca

Release: https://github.com/gandazgul/mnemoteca/releases/tag/v0.3.2

Windows archive:
https://github.com/gandazgul/mnemoteca/releases/download/v0.3.2/mnemoteca_0.3.2_windows_amd64.zip

Published extracted mnemoteca.exe SHA-256:
0a17898f3034c9f772933c41547d17b890a019ee91dafc355986d2a24ed99e24

Please confirm the disposition of this executable under the identified ASR
rule and advise whether further evidence or changes to our distribution are
needed. We understand that a clean malware scan alone does not establish ASR
reputation or guarantee that the existing policy will allow execution.

## Submission checklist

1. Compare the affected file's SHA-256 using `Get-FileHash -Algorithm SHA256`.
   If it differs, report and attach the actual affected file and its hash.
2. Attach the exact executable through the portal's supported upload mechanism
   when requested. Include the matching event. Local account names and unrelated
   paths have intentionally been omitted from this draft.
3. If Microsoft requests endpoint diagnostic bundles, obtain them through the
   organization's approved process; these can contain additional device data.
4. Keep the submission ID and Microsoft's response. Approval, a changed
   reputation decision, and a completion date are not guaranteed.
