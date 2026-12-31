package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The text travels in a variable, so nothing in it can become part of the script.
const toastScript = `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml('<toast activationType="protocol" launch="http://` + adminAddr + `/show"><visual><binding template="ToastGeneric"><text>ChatConnector</text><text>' + [Security.SecurityElement]::Escape($env:CHATCONNECTOR_TEXT) + '</text></binding></visual></toast>')
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('ChatConnector').Show((New-Object Windows.UI.Notifications.ToastNotification $xml))`

// notifyUser shows a Windows notification. A click opens a page of this program that opens the window.
func notifyUser(text string, _ func()) error {
	// Windows drops notifications of programs it does not know by name.
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\ChatConnector`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	err = key.SetStringValue("DisplayName", "ChatConnector")
	key.Close()
	if err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", toastScript)
	cmd.Env = append(os.Environ(), "CHATCONNECTOR_TEXT="+text)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}
