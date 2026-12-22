; levi-dpi'nin Windows kurulum programı. packaging/windows/derle.ps1 derler.
; Program tarafındaki karşılığı: cmd/levi-dpi-tray/setup_windows.go

#ifndef Surum
  #error Sürüm verilmedi, packaging/windows/derle.ps1 ile derle
#endif

[Setup]
AppId={{6D0C6D1B-3E0B-4C0E-9B5B-5B7C1B0A9E42}
AppName=levi-dpi
AppVersion={#Surum}
AppVerName=levi-dpi {#Surum}
AppPublisher=Ömer Aydın
AppPublisherURL=https://omeraydin00.github.io/levi-dpi/
AppSupportURL=https://github.com/omeraydin00/levi-dpi/issues
AppUpdatesURL=https://github.com/omeraydin00/levi-dpi/releases/latest
VersionInfoVersion={#Surum}
VersionInfoDescription=levi-dpi kurulumu
VersionInfoCopyright=© 2026 Ömer Aydın, MIT lisansı
; Açılış görevi programı yönetici yetkisiyle başlatır, sürücü de buradan
; yüklenir. Klasör bu yüzden sabit: yalnızca yöneticinin yazabildiği bir yer.
PrivilegesRequired=admin
DefaultDirName={autopf}\levi-dpi
DisableDirPage=yes
UsePreviousAppDir=no
DisableProgramGroupPage=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
; Açılışta başlatma programın menüsünden de değişir; geçen kurulumdaki
; seçim değil, görevin şimdiki durumu esas alınır (CurPageChanged).
UsePreviousTasks=no
; Açık levi-dpi'yi aşağıdaki kod kapatır.
CloseApplications=no
OutputDir=..\..\dist
OutputBaseFilename=levi-dpi-kur
SetupIconFile=..\levi-dpi.ico
UninstallDisplayIcon={app}\levi-dpi.exe
WizardStyle=modern dynamic

[Languages]
Name: "tr"; MessagesFile: "compiler:Languages\Turkish.isl"

[Tasks]
Name: "acilis"; Description: "Windows açılınca levi-dpi'yi başlat"
Name: "masaustu"; Description: "Masaüstüne kısayol koy"; Flags: unchecked

[Files]
Source: "..\..\dist\levi-dpi.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"
; Klasör adı divert/system_windows.go ile aynı olmalı.
Source: "..\..\divert\bin\WinDivert.dll"; DestDir: "{app}\windivert-2.2.2"
Source: "..\..\divert\bin\WinDivert64.sys"; DestDir: "{app}\windivert-2.2.2"; Flags: uninsrestartdelete
Source: "..\..\divert\bin\WinDivert-LICENSE.txt"; DestDir: "{app}\windivert-2.2.2"

[Icons]
Name: "{autoprograms}\levi-dpi"; Filename: "{app}\levi-dpi.exe"
Name: "{autodesktop}\levi-dpi"; Filename: "{app}\levi-dpi.exe"; Tasks: masaustu

[Run]
; Kurulum zaten yönetici; ikinci kez izin sorulmasın.
Filename: "{app}\levi-dpi.exe"; Description: "levi-dpi'yi şimdi aç"; Flags: postinstall nowait runascurrentuser skipifsilent

[UninstallRun]
Filename: "{app}\levi-dpi.exe"; Parameters: "--temizle"; RunOnceId: "temizle"

[UninstallDelete]
; Programın kendi indirdiği güncelleme (update/install_windows.go).
Type: filesandordirs; Name: "{app}\guncelleme"
; 0.2.8 ve öncesi bu klasörü kendisi açıyordu. Kurulum, orada bulduğu aynı
; sürümdeki sürücüyü atlar ve atladığı dosyayı kaldırırken silmez.
Type: files; Name: "{app}\windivert-2.2.2\WinDivert64.sys"
Type: dirifempty; Name: "{app}\windivert-2.2.2"
Type: dirifempty; Name: "{app}"

[Code]
const
  ProgramKilidi = 'Local\levi-dpi-tepsi';
  KapanOlayi = 'Local\levi-dpi-kapan';
  OlayDegistir = $0002; { EVENT_MODIFY_STATE }

function OpenEvent(Access: DWORD; Inherit: BOOL; Name: String): THandle;
  external 'OpenEventW@kernel32.dll stdcall';
function SetEvent(Event: THandle): BOOL;
  external 'SetEvent@kernel32.dll stdcall';
function CloseHandle(Handle: THandle): BOOL;
  external 'CloseHandle@kernel32.dll stdcall';

var
  GorevSecildi: Boolean;
  Kuruldu: Boolean;

{ Açık levi-dpi'ye kapanmasını söyler ve bekler. Zorla kapatılmaz: program
  kapanırken proxy ayarını geri alır. 0.2.8 ve öncesi bu isteği tanımaz,
  onu kullanıcı kapatır. }
function ProgramiKapat: Boolean;
var
  Olay: THandle;
  I: Integer;
begin
  Result := not CheckForMutexes(ProgramKilidi);
  while not Result do
  begin
    Olay := OpenEvent(OlayDegistir, False, KapanOlayi);
    if Olay <> 0 then
    begin
      SetEvent(Olay);
      CloseHandle(Olay);
      for I := 1 to 75 do
      begin
        if not CheckForMutexes(ProgramKilidi) then
          Break;
        Sleep(200);
      end;
    end;
    Result := not CheckForMutexes(ProgramKilidi);
    if not Result then
      if SuppressibleMsgBox('levi-dpi şu an açık.' + #13#10#13#10 +
        'Saatin yanındaki simgesine sağ tıklayıp Çıkış de, sonra Yeniden Dene''ye bas.',
        mbError, MB_RETRYCANCEL, IDCANCEL) = IDCANCEL then
        Exit;
  end;
end;

function AcilisGoreviVar: Boolean;
var
  Kod: Integer;
begin
  Result := Exec(ExpandConstant('{sys}\schtasks.exe'), '/Query /TN levi-dpi', '',
    SW_HIDE, ewWaitUntilTerminated, Kod) and (Kod = 0);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpSelectTasks) and not GorevSecildi then
  begin
    GorevSecildi := True;
    { Daha önce kullanılmışsa kapatılmış bir seçim geri açılmaz. Komut
      satırında /TASKS verilmişse ona uyulur. }
    if (ExpandConstant('{param:TASKS|-}') = '-') and
      FileExists(ExpandConstant('{autopf}\levi-dpi\windivert-2.2.2\WinDivert.dll')) and
      not AcilisGoreviVar then
      WizardSelectTasks('!acilis');
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if not ProgramiKapat then
    Result := 'levi-dpi açık olduğu için kurulamadı. Kapatıp yeniden dene.';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Istek: String;
  Kod: Integer;
begin
  if CurStep <> ssPostInstall then
    Exit;
  { Görev her durumda yazılır ya da silinir: eski sürümün kurduğu görev
    programı masaüstünden ya da İndirilenler'den başlatıyordu. }
  if WizardIsTaskSelected('acilis') then
    Istek := '--acilis-ac'
  else
    Istek := '--acilis-kapat';
  if not Exec(ExpandConstant('{app}\levi-dpi.exe'), Istek, '', SW_HIDE,
    ewWaitUntilTerminated, Kod) or (Kod <> 0) then
    SuppressibleMsgBox('Açılışta başlatma ayarlanamadı. Program kuruldu; ' +
      'ayarı simgesinin menüsünden yapabilirsin.', mbInformation, MB_OK, IDOK);
  Kuruldu := True;
end;

{ Kurulumu programın kendisi başlattıysa (/GUNCELLEME=1) program yeniden
  açılır. Kurulum yarıda kaldıysa ve program kapatılmışsa eldeki sürüm açılır;
  yoksa kullanıcı, siteler neden kapandı anlamazdı. }
procedure DeinitializeSetup;
var
  Istek: String;
  Kod: Integer;
begin
  if ExpandConstant('{param:GUNCELLEME|0}') <> '1' then
    Exit;
  if Kuruldu then
    Istek := ''
  else if CheckForMutexes(ProgramKilidi) then
    Exit
  else
    Istek := '--guncelleme-basarisiz';
  Exec(ExpandConstant('{autopf}\levi-dpi\levi-dpi.exe'), Istek, '', SW_SHOWNORMAL,
    ewNoWait, Kod);
end;

function InitializeUninstall: Boolean;
begin
  Result := ProgramiKapat;
end;
