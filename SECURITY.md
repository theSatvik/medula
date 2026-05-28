# Security

## Trust Model

Medula is local-first. It does not call AI model providers, does not store API keys, and does not need provider credentials.

Medula does store queued prompts locally in:

```text
~/.config/medula/medula.db
```

Treat that database as private user data.

## macOS Permissions

Desktop automation features may use:

- Accessibility permission, to focus apps and send keystrokes
- Clipboard access, to paste prompts and capture selected text
- A user LaunchAgent, when installed through `medula service install`

These permissions are only needed for automation workflows. The core queue commands work without model credentials.

## Proxy Mode

The optional proxy mode is for local rate-limit detection experiments. It should be enabled explicitly with `--proxy`; do not run it unless you understand the local CA certificate and HTTPS inspection implications.

## Reporting A Vulnerability

Open a private security advisory on GitHub if available. If that is not available, contact the maintainer directly and avoid posting exploit details in a public issue.

Please include:

- Medula version or commit
- macOS version
- Steps to reproduce
- Impact and affected data, if known
