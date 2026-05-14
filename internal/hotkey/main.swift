import Carbon
import Cocoa

var hotKeyRef: EventHotKeyRef?

func runMedulaCapture() {
    let task = Process()
    let home = NSHomeDirectory()
    let paths = ["\(home)/go/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"]
    task.environment = ProcessInfo.processInfo.environment
    task.environment?["PATH"] = paths.joined(separator: ":")
    task.executableURL = URL(fileURLWithPath: "/usr/bin/env")
    task.arguments = ["medula", "capture", "--app", "codex"]
    try? task.run()
}

func hotkeyHandler( _: EventRef?, _: UnsafeMutableRawPointer?) -> OSStatus {
    runMedulaCapture()
    return noErr
}

let callback: EventHandlerProcPtr = hotkeyHandler as! EventHandlerProcPtr

let eventSpec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
InstallEventHandler(GetApplicationEventTarget(), callback, 1, &eventSpec, nil, nil)

let modifiers = UInt32(cmdKey) | UInt32(optionKey)
let hotKeyID = EventHotKeyID(signature: 0x4D4544, id: 1)
RegisterEventHotKey(UInt32(kVK_ANSI_M), modifiers, hotKeyID, GetApplicationEventTarget(), 0, &hotKeyRef)

signal(SIGINT) { _ in
    if let ref = hotKeyRef { UnregisterEventHotKey(ref) }
    exit(0)
}
signal(SIGTERM) { _ in
    if let ref = hotKeyRef { UnregisterEventHotKey(ref) }
    exit(0)
}

CFRunLoopRun()
