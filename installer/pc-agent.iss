; PC Agent installer. Build with:
;   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" /DMyAppVersion=0.4.0 installer\pc-agent.iss
; The agent binaries must already be at dist\pc-agent.exe and
; dist\pc-agent-session.exe.

#ifndef MyAppVersion
  #define MyAppVersion "0.0.0"
#endif

#define MyAppName "PC Agent"
#define MyAppPublisher "gravity-ds"
#define MyAppURL "https://github.com/gravity-ds/hass-pc-service"

[Setup]
AppId={{8E0D5B57-4B7B-4B3E-9B4A-6F3F1C2D7A11}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
AppUpdatesURL={#MyAppURL}
VersionInfoVersion={#MyAppVersion}
DefaultDirName={autopf}\PC Agent
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
LicenseFile=..\LICENSE
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=commandline
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\dist
OutputBaseFilename=pc-agent-setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
SetupLogging=yes
CloseApplications=no
RestartApplications=no
UninstallDisplayName={#MyAppName}
UninstallDisplayIcon={app}\pc-agent.exe
MinVersion=10.0.17763

[Files]
Source: "..\dist\pc-agent.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\pc-agent-session.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\PC Agent settings"; Filename: "http://127.0.0.1:8766"
Name: "{group}\Uninstall {#MyAppName}"; Filename: "{uninstallexe}"

[Run]
Filename: "http://127.0.0.1:8766"; Description: "Open the pairing page"; Flags: postinstall shellexec nowait skipifsilent

[UninstallRun]
Filename: "{app}\pc-agent.exe"; Parameters: "-uninstall"; Flags: waituntilterminated runhidden; RunOnceId: "RemovePCService"

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  { Stop the service and any session helper before replacing the binary. }
  Exec(ExpandConstant('{sys}\net.exe'), 'stop PCAgent /y', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM pc-agent.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Result := '';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssPostInstall then
  begin
    if (not Exec(ExpandConstant('{app}\pc-agent.exe'), '-install -quiet', ExpandConstant('{app}'),
                 SW_HIDE, ewWaitUntilTerminated, ResultCode)) or (ResultCode <> 0) then
    begin
      if WizardSilent then
        Log('pc-agent -install failed with exit code ' + IntToStr(ResultCode))
      else
        MsgBox('The PC Agent service could not be installed.' + #13#10 +
               'Run "pc-agent.exe -install" from an elevated prompt and check' + #13#10 +
               '%ProgramData%\pc-agent\agent.log for details.',
               mbError, MB_OK);
    end;
  end;
end;
