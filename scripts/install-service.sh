#!/bin/bash
# Installs "Medula Capture" as a macOS Service so you can bind it
# to any keyboard shortcut in System Settings.
#
# Usage:
#   chmod +x install-service.sh
#   ./install-service.sh
#
# Then go to:
#   System Settings → Keyboard → Keyboard Shortcuts → Services
# Find "Medula Capture" in the list, assign a hotkey.

set -euo pipefail

SERVICE_NAME="Medula Capture"
WORKFLOW_DIR="$HOME/Library/Services/$SERVICE_NAME.workflow"
WORKFLOW_CONTENTS="$WORKFLOW_DIR/Contents"

mkdir -p "$WORKFLOW_CONTENTS"

# Info.plist
cat > "$WORKFLOW_CONTENTS/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>NSServices</key>
	<array>
		<dict>
			<key>NSMenuItem</key>
			<dict>
				<key>default</key>
				<string>Queue in Medula</string>
			</dict>
			<key>NSMessage</key>
			<string>runWorkflowAsService</string>
			<key>NSSendTypes</key>
			<array>
				<string>public.plain-text</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
EOF

# document.wflow
cat > "$WORKFLOW_CONTENTS/document.wflow" <<'WFEOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMApplicationBuild</key>
	<string></string>
	<key>AMApplicationVersion</key>
	<string></string>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMAccepts</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Optional</key>
					<true/>
					<key>Types</key>
					<array>
						<string>public.plain-text</string>
					</array>
				</dict>
				<key>AMActionVersion</key>
				<string>1.1.1</string>
				<key>AMApplication</key>
				<string>iTerm2</string>
				<key>AMParameterProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<dict>
						<key>AMAccepts</key>
						<dict>
							<key>Container</key>
							<string>List</string>
							<key>Optional</key>
							<true/>
							<key>Types</key>
							<array>
								<string>public.plain-text</string>
							</array>
						</dict>
					</dict>
					<key>inputMethod</key>
					<dict>
						<key>AMAccepts</key>
						<dict>
							<key>Container</key>
							<string>List</string>
							<key>Optional</key>
							<true/>
							<key>Types</key>
							<array>
								<string>com.apple.cocoa.string</string>
							</array>
						</dict>
					</dict>
					<key>outputMethod</key>
					<dict/>
					<key>timeout</key>
					<dict/>
				</dict>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>export PATH="$HOME/go/bin:/usr/local/bin:$PATH"
medula capture --clear</string>
					<key>inputMethod</key>
					<integer>0</integer>
					<key>outputMethod</key>
					<integer>0</integer>
					<key>timeout</key>
					<integer>0</integer>
				</dict>
				<key>ActionUUID</key>
				<string>medula-capture-action</string>
				<key>BundleIdentifier</key>
				<string>com.apple.automator.RunShellScript</string>
				<key>CFBundleIdentifier</key>
				<string>com.apple.automator.RunShellScript</string>
				<key>CanShowItems</key>
				<true/>
				<key>Category</key>
				<dict>
					<key>AMCategoryName</key>
					<string>Text</string>
				</dict>
				<key>ConstrainedInput</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Types</key>
					<array>
						<string>public.plain-text</string>
					</array>
				</dict>
				<key>DisableOutput</key>
				<dict>
					<key>Container</key>
					<string>List</string>
				</dict>
				<key>IsRequired</key>
				<true/>
				<key>Location</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>Name</key>
				<string>Run Shell Script</string>
				<key>NibName</key>
				<string>RunShellScriptCell</string>
				<key>Output</key>
				<dict>
					<key>Container</key>
					<string>List</string>
				</dict>
				<key>UsesInput</key>
				<true/>
			</dict>
			<key>actionDescription</key>
			<string>Queues selected text in Medula</string>
			<key>actionName</key>
			<string>Run Shell Script</string>
			<key>actionUUID</key>
			<string>medula-capture-action</string>
			<key>isViewVisible</key>
			<false/>
		</dict>
	</array>
	<key>canShowSelectedTextWhenRecording</key>
	<false/>
	<key>inputType</key>
	<string>text</string>
	<key>outputType</key>
	<string>text</string>
	<key>presentationMode</key>
	<integer>2</integer>
	<key>showWhenRun</key>
	<false/>
	<key>uuid</key>
	<string>medula-capture-workflow</string>
</dict>
</plist>
WFEOF

echo "✓ Installed '$SERVICE_NAME'"
echo ""
echo "Now go to:"
echo "  System Settings → Keyboard → Keyboard Shortcuts → Services"
echo ""
echo "Find 'Queue in Medula' under 'Text', click it, and assign a hotkey"
echo "(e.g. Option+Shift+M)."
echo ""
echo "Then select text in any app and hit that hotkey to queue it in Medula."
