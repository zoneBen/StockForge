; StockForge Windows x64 client-only installer (Inno Setup 6)
; Build with:
;   ISCC.exe /DSTOCKFORGE_VERSION=1.0.0 deploy\windows\StockForgeClient.iss
; Expected staging layout (created by the release workflow):
;   dist\windows-client\bin\StockForge.exe
;   dist\windows-client\bin\*.dll
;
; 该安装包只安装桌面客户端（StockForge.exe + 运行库），不包含 MySQL、
; 服务端、NSSM、Windows 服务或防火墙规则。客户端登录页连接局域网服务器。

#ifndef STOCKFORGE_VERSION
  #define STOCKFORGE_VERSION "0.0.0"
#endif

#define MyAppName "StockForge Client"
#define MyAppPublisher "StockForge"
#define MyAppExeName "StockForge.exe"

[Setup]
; AppId 必须与服务端一体安装包（StockForge.iss）不同，避免互相覆盖/误卸载。
AppId={{B4E7A1D2-8C3F-4B59-9E6A-1D2F3A4B5C60}
AppName={#MyAppName}
AppVersion={#STOCKFORGE_VERSION}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\StockForge Client
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\..\dist\windows-client\installer
OutputBaseFilename=StockForge-Client-{#STOCKFORGE_VERSION}-windows-x64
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

[Files]
Source: "..\..\dist\windows-client\bin\StockForge.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows-client\bin\*.dll"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\..\dist\windows-client\bin\SumatraPDF.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "client-README.txt"; DestDir: "{app}"; DestName: "README.txt"; Flags: ignoreversion
Source: "SumatraPDF-LICENSE.txt"; DestDir: "{app}\share"; Flags: ignoreversion

[Icons]
Name: "{group}\StockForge Client"; Filename: "{app}\bin\{#MyAppExeName}"
Name: "{group}\客户端说明"; Filename: "{app}\README.txt"
Name: "{group}\卸载 StockForge Client"; Filename: "{uninstallexe}"
Name: "{autodesktop}\StockForge Client"; Filename: "{app}\bin\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\bin\{#MyAppExeName}"; Description: "启动 StockForge Client"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}\bin"
