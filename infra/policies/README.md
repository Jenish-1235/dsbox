# Agent policies

Copied from ADLC's `iam/aws/` at commit `1419fad` (Jenish-1235/adlc), where
they are written and explained. Copy them again when ADLC changes them.

| File | ADLC file | Used by |
|---|---|---|
| `agent-read-only.json` | `iam/aws/read-only.json` | `<hostname>-<owner>-agent-read-only`, next to AWS's `ViewOnlyAccess` |
| `agent-write-no-delete.json` | `iam/aws/write-no-delete.json` | `<hostname>-<owner>-agent-sandbox` |
