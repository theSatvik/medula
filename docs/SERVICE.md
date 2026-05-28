# Service Management

Medula can run either as a foreground/background CLI process or as a user `launchd` service.

## Local Debug Flow

```bash
medula start --foreground
```

Use this while developing because logs print directly and Ctrl+C stops the daemon cleanly.

## User Service Flow

```bash
medula service install
medula service start
medula service status
medula service stop
medula service uninstall
```

The service installs a LaunchAgent at:

```text
~/Library/LaunchAgents/com.satvikshrivas.medula.plist
```

Launchd logs go to:

```text
~/.config/medula/medula.launchd.log
~/.config/medula/medula.launchd.err.log
```

The daemon itself logs to:

```text
~/.config/medula/medula.log
```

## Install Options

`service install` accepts the same worker timing options as `start`:

```bash
medula service install --worker codex --cooldown 15s --response-time 30s
```

The generated service runs `medula daemon` directly. It does not install hotkeys, modify shell profiles, or generate proxy certificates.

## Process Ownership

Medula writes PID files for the daemon and its owned `caffeinate` process:

```text
~/.config/medula/medula.pid
~/.config/medula/caffeinate.pid
```

`medula stop` signals only the daemon PID from Medula's PID file. It does not kill unrelated `caffeinate` processes on the machine.
