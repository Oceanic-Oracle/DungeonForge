[Setup]
AppId=DungeonForge
AppName=DungeonForge
AppVersion=1.0
DefaultDirName={localappdata}\Programs\DungeonForge
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
OutputDir=..\..\bin
OutputBaseFilename=DungeonForge-Setup
SetupIconFile=..\..\.tools\release\game.ico
UninstallDisplayIcon={app}\client.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
DisableProgramGroupPage=yes
DisableWelcomePage=no

[Languages]
Name: "ru"; MessagesFile: "compiler:Languages\Russian.isl"

[Tasks]
Name: "desktopicon"; Description: "Создать ярлык игры на рабочем столе"

[Files]
Source: "..\..\.tools\release\ThirdParty.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\.tools\release\client.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\.tools\release\server.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\assets\raylib.dll"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\assets\raylib-LICENSE.txt"; DestDir: "{app}"
Source: "..\..\assets\stylized\*"; DestDir: "{app}\assets\stylized"; Flags: recursesubdirs ignoreversion

[Icons]
Name: "{userprograms}\DungeonForge\DungeonForge"; Filename: "{app}\client.exe"; WorkingDir: "{app}"
Name: "{userdesktop}\DungeonForge"; Filename: "{app}\client.exe"; WorkingDir: "{app}"; Tasks: desktopicon
Name: "{userprograms}\DungeonForge\Сервер DungeonForge"; Filename: "{app}\server.exe"; WorkingDir: "{app}"

[Run]
Filename: "{app}\client.exe"; WorkingDir: "{app}"; Description: "Запустить DungeonForge"; Flags: postinstall nowait skipifsilent

[Code]
var
  ServerPage: TInputQueryWizardPage;

procedure InitializeWizard;
begin
  ServerPage := CreateInputQueryPage(wpSelectDir, 'Подключение к игре',
    'На каком компьютере запущен сервер?',
    'Введите IP-адрес или имя сервера друга. Например, 192.168.1.25:7777.' + #13#10#13#10 +
    'Если вы сами запускаете сервер, оставьте 127.0.0.1:7777. Перед игрой откройте «Сервер DungeonForge» в меню «Пуск».' + #13#10#13#10 +
    'Адрес сохраняется в client.json (поле server); его можно изменить там и без повторной установки.');
  ServerPage.Add('Адрес сервера и порт UDP', False);
  ServerPage.Values[0] := GetPreviousData('Server', '127.0.0.1:7777');
end;

function GetAddress(Param: String): String;
begin
  Result := Trim(ServerPage.Values[0]);
  if Pos(':', Result) = 0 then Result := Result + ':7777';
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Address, Host, Port: String;
  I, Separator: Integer;
begin
  Result := True;
  if CurPageID <> ServerPage.ID then Exit;
  Address := GetAddress('');
  Separator := Pos(':', Address);
  Host := Copy(Address, 1, Separator - 1);
  Port := Copy(Address, Separator + 1, Length(Address));
  Result := (Length(Host) > 0) and (Length(Host) <= 253) and
    (StrToIntDef(Port, 0) > 0) and (StrToIntDef(Port, 0) <= 65535);
  for I := 1 to Length(Host) do
    if Pos(Host[I], 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-') = 0 then Result := False;
  for I := 1 to Length(Port) do
    if Pos(Port[I], '0123456789') = 0 then Result := False;
  if not Result then
    MsgBox('Укажите IPv4 или имя сервера и порт от 1 до 65535. Например, 192.168.1.25:7777.', mbError, MB_OK);
end;

procedure RegisterPreviousData(PreviousDataKey: Integer);
begin
  SetPreviousData(PreviousDataKey, 'Server', GetAddress(''));
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Content: String;
begin
  if CurStep = ssPostInstall then
  begin
    Content := '{' + #13#10 +
      '  "language": "ru",' + #13#10 +
      '  "fullscreen": true,' + #13#10 +
      '  "fps": 60,' + #13#10 +
      '  "renderer": "3d",' + #13#10 +
      '  "debug": false,' + #13#10 +
      '  "assets": "assets/stylized",' + #13#10 +
      '  "server": "' + GetAddress('') + '"' + #13#10 +
      '}' + #13#10;
    if not SaveStringToFile(ExpandConstant('{app}\client.json'), Content, False) then
      MsgBox('Не удалось записать client.json. Укажите адрес сервера в поле server вручную.', mbInformation, MB_OK);
  end;
end;
