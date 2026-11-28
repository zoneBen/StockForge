; StockForge Windows x64 installer (Inno Setup 6)
; Build with:
;   ISCC.exe /DSTOCKFORGE_VERSION=1.0.0 deploy\windows\StockForge.iss
; Expected staging layout (created by the release workflow):
;   dist\windows\StockForge.exe
;   dist\windows\stockforge-server.exe
;   dist\windows\mysql\bin\mysqld.exe ...
;   dist\windows\nssm.exe

#ifndef STOCKFORGE_VERSION
  #define STOCKFORGE_VERSION "0.0.0"
#endif

#define MyAppName "StockForge"
#define MyAppPublisher "StockForge"
#define MyAppExeName "StockForge.exe"

[Setup]
AppId={{7E2C3F1A-6A5D-4A7B-9C2E-5F0D8B1A3C44}
AppName={#MyAppName}
AppVersion={#STOCKFORGE_VERSION}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\StockForge
DefaultGroupName=StockForge
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\..\dist\windows\installer
OutputBaseFilename=StockForge-{#STOCKFORGE_VERSION}-windows-x64
Compression=lzma2/ultra64
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
WizardStyle=modern
SetupIconFile=..\..\desktop\src-tauri\icons\icon.ico
UninstallDisplayIcon={app}\bin\{#MyAppExeName}
CloseApplications=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "快捷方式:"; Flags: checkedonce
Name: "startservice"; Description: "安装并启动 StockForge 服务（MySQL + API）"; GroupDescription: "服务:"; Flags: checkedonce

[Files]
Source: "..\..\dist\windows\StockForge.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows\*.dll"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\..\dist\windows\stockforge-server.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows\SumatraPDF.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows\nssm.exe"; DestDir: "{app}\tools"; Flags: ignoreversion
Source: "..\..\dist\windows\mysql\*"; DestDir: "{app}\mysql"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "install-service.ps1"; DestDir: "{app}\scripts"; Flags: ignoreversion
Source: "uninstall-service.ps1"; DestDir: "{app}\scripts"; Flags: ignoreversion
Source: "..\..\deploy\env\config.example.yaml"; DestDir: "{app}\etc"; DestName: "config.example.yaml"; Flags: ignoreversion
Source: "SumatraPDF-LICENSE.txt"; DestDir: "{app}\share"; Flags: ignoreversion

[Dirs]
Name: "{app}\etc"; Permissions: admins-full system-full
Name: "{app}\data"; Permissions: admins-full system-full
Name: "{app}\data\files"; Permissions: admins-full system-full
Name: "{app}\data\pdf-cache"; Permissions: admins-full system-full
Name: "{app}\data\print-spool"; Permissions: admins-full system-full
Name: "{app}\logs"; Permissions: admins-full system-full
Name: "{app}\share"; Permissions: admins-full system-full
Name: "{app}\share\fonts"; Permissions: admins-full system-full
Name: "{app}\share\templates"; Permissions: admins-full system-full

[Icons]
Name: "{group}\StockForge"; Filename: "{app}\bin\{#MyAppExeName}"
Name: "{group}\卸载 StockForge"; Filename: "{uninstallexe}"
Name: "{autodesktop}\StockForge"; Filename: "{app}\bin\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\scripts\install-service.ps1"" -AppDir ""{app}"" -Version ""{#STOCKFORGE_VERSION}"""; StatusMsg: "正在初始化内嵌 MySQL 并安装服务..."; Flags: runhidden waituntilterminated; Tasks: startservice

[UninstallRun]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\scripts\uninstall-service.ps1"" -AppDir ""{app}"""; Flags: runhidden waituntilterminated; RunOnceId: "StockForgeRemoveServices"

[UninstallDelete]
Type: filesandordirs; Name: "{app}\mysql"
Type: filesandordirs; Name: "{app}\bin"
Type: filesandordirs; Name: "{app}\tools"
Type: filesandordirs; Name: "{app}\scripts"
Type: filesandordirs; Name: "{app}\share"
; data/logs/etc are intentionally kept on uninstall so business data survives.
