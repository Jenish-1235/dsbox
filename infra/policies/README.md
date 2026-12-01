# Agent policies

Copied from ADLC's `iam/aws/` (Jenish-1235/adlc), where they are written and
explained: the first two at commit `1419fad`, the teardown policy from ADLC's
`previews` change. Copy them again when ADLC changes them.

| File | ADLC file | Used by |
|---|---|---|
| `agent-read-only.json` | `iam/aws/read-only.json` | `<hostname>-<owner>-agent-read-only`, next to AWS's `ViewOnlyAccess` |
| `agent-write-no-delete.json` | `iam/aws/write-no-delete.json` | `<hostname>-<owner>-agent-sandbox` |
| `agent-preview-teardown.json` | `iam/aws/preview-teardown.json` | `<hostname>-<owner>-agent-preview-teardown` (deploy previews), assumed by the devbox, never by an agent |
