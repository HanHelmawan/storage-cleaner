#Requires -Version 5.1
# =====================================================================
#  BersihDisk GUI v3 - Pemindai & Pembersih Disk (aman)
#  - Pilih drive: C:, D:, atau drive fixed lainnya
#  - Scan cache/sisa yang AMAN dihapus
#  - Scan file besar + scan mendalam file tersembunyi
#  - Item berbahaya ditandai JANGAN DIHAPUS (tidak bisa dicentang)
#  - Penghapusan per-file; file terkunci dilewati
#  - Default MODE SIMULASI (tidak menghapus apa pun)
# =====================================================================

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName Microsoft.VisualBasic
[System.Windows.Forms.Application]::EnableVisualStyles()

$script:IsAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$UserHome = $env:USERPROFILE
$LocalApp = $env:LOCALAPPDATA
$RoamApp  = $env:APPDATA
$LogFile  = Join-Path $UserHome 'BersihDisk-log.txt'
$script:Busy = $false

# Aplikasi yang boleh ditutup otomatis (hanya jika opsi dicentang)
$script:CloseAllow = @('chrome', 'msedge', 'Code', 'Discord', 'steam', 'steamwebhelper', 'Arduino IDE', 'arduino')

# ---------------------------------------------------------------------
#  Fungsi bantu
# ---------------------------------------------------------------------
function Format-Size([double]$b) {
    if ($b -ge 1GB) { return ('{0:N2} GB' -f ($b / 1GB)) }
    if ($b -ge 1MB) { return ('{0:N0} MB' -f ($b / 1MB)) }
    if ($b -ge 1KB) { return ('{0:N0} KB' -f ($b / 1KB)) }
    return ('{0:N0} B' -f $b)
}

function Write-Log([string]$text) {
    try {
        Add-Content -LiteralPath $LogFile -Value ('{0}  {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $text) -Encoding UTF8
    } catch {}
}

function Pump { [System.Windows.Forms.Application]::DoEvents() }

function Get-FixedDrives {
    $r = @()
    foreach ($d in [System.IO.DriveInfo]::GetDrives()) {
        try {
            if ($d.DriveType -eq [System.IO.DriveType]::Fixed -and $d.IsReady) { $r += $d.Name.Substring(0, 1) }
        } catch {}
    }
    if ($r.Count -eq 0) { $r = @($env:SystemDrive.Substring(0, 1)) }
    return @($r | Select-Object -Unique | Sort-Object)
}

function Get-DirSize([string]$path) {
    $total = [int64]0
    if (-not (Test-Path -LiteralPath $path -PathType Container)) { return $total }
    $stack = New-Object System.Collections.Generic.Stack[string]
    $stack.Push($path)
    $tick = 0
    while ($stack.Count -gt 0) {
        $d = $stack.Pop()
        $tick++
        if (($tick % 40) -eq 0) { Pump }
        try {
            $di = New-Object System.IO.DirectoryInfo($d)
            foreach ($f in $di.EnumerateFiles()) { $total += $f.Length }
            foreach ($s in $di.EnumerateDirectories()) {
                if ($s.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { continue }
                $stack.Push($s.FullName)
            }
        } catch {}
    }
    return $total
}

function Test-Excluded([string]$path, $prefixes) {
    foreach ($x in $prefixes) {
        if ($path.StartsWith($x, [System.StringComparison]::OrdinalIgnoreCase)) { return $true }
    }
    return $false
}

function Find-LargeFiles([string]$root, [int64]$minBytes, $excludePrefixes) {
    $found = New-Object System.Collections.ArrayList
    $stack = New-Object System.Collections.Generic.Stack[string]
    $stack.Push($root)
    $tick = 0
    while ($stack.Count -gt 0) {
        $dir = $stack.Pop()
        $tick++
        if (($tick % 25) -eq 0) { $lblStatus.Text = 'Mencari file besar: ' + $dir; Pump }
        try {
            $di = New-Object System.IO.DirectoryInfo($dir)
            foreach ($f in $di.EnumerateFiles()) {
                if ($f.Length -lt $minBytes) { continue }
                if ($f.Attributes -band [System.IO.FileAttributes]::Hidden) { continue }
                [void]$found.Add($f)
            }
            foreach ($s in $di.EnumerateDirectories()) {
                if ($s.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { continue }
                if (Test-Excluded $s.FullName $excludePrefixes) { continue }
                $stack.Push($s.FullName)
            }
        } catch {}
    }
    return ,$found
}

function Find-HiddenFiles([string]$root, [int64]$minBytes, $excludePrefixes) {
    $found = New-Object System.Collections.ArrayList
    $stack = New-Object System.Collections.Generic.Stack[string]
    $stack.Push($root)
    $tick = 0
    while ($stack.Count -gt 0) {
        $dir = $stack.Pop()
        $tick++
        if (($tick % 25) -eq 0) { $lblStatus.Text = 'Scan mendalam (file tersembunyi): ' + $dir; Pump }
        try {
            $di = New-Object System.IO.DirectoryInfo($dir)
            foreach ($f in $di.EnumerateFiles()) {
                if ($f.Length -lt $minBytes) { continue }
                if (-not ($f.Attributes -band [System.IO.FileAttributes]::Hidden)) { continue }
                [void]$found.Add($f)
            }
            foreach ($s in $di.EnumerateDirectories()) {
                if ($s.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { continue }
                if (Test-Excluded $s.FullName $excludePrefixes) { continue }
                $stack.Push($s.FullName)
            }
        } catch {}
    }
    return ,$found
}

function Get-RunningProcs($names) {
    $r = @()
    foreach ($n in $names) {
        if (Get-Process -Name $n -ErrorAction SilentlyContinue) { $r += $n }
    }
    return $r
}

function New-Def($Name, $Paths, $Note, $Procs = @(), $Root = $null, $Mode = 'Contents') {
    $pl = @($Paths | Where-Object { $_ })
    if (-not $Root) { $Root = $pl[0] }
    [pscustomobject]@{ Name = $Name; Paths = $pl; Root = $Root; Note = $Note; Procs = $Procs; Mode = $Mode }
}

function New-Entry($Status, $Name, $Path, $Paths, $Mode, [int64]$Size, $Note, $Procs = @(), [bool]$Hidden = $false) {
    [pscustomobject]@{ Status = $Status; Name = $Name; Path = $Path; Paths = @($Paths); Mode = $Mode; Size = $Size; Note = $Note; Procs = $Procs; Hidden = $Hidden }
}

# Drive yang sedang dipakai dan daftar drive yang bisa dipilih
$script:Drives = @(Get-FixedDrives)
$script:TargetDrive = $env:SystemDrive.Substring(0, 1)

# Folder di akar drive yang tidak boleh dipindai/dihapus
$script:SkipTop = @('Windows', 'Program Files', 'Program Files (x86)', 'ProgramData', '$Recycle.Bin',
    'System Volume Information', 'Recovery', 'WindowsApps', 'Games', 'Steam', 'SteamLibrary',
    'XboxGames', 'Epic Games', 'Riot Games', 'GOG Games', 'Battle.net', 'Documents', 'Desktop',
    'Pictures', 'Saved Games', 'Contacts', 'source', 'src', 'StudioProjects', 'OneDrive')

# ---------------------------------------------------------------------
#  Daftar lokasi AMAN (cache/sisa yang dibuat ulang otomatis)
# ---------------------------------------------------------------------
function Get-SafeDefs([string]$drive) {
    $defs = @()
    $defs += New-Def 'File sementara (Temp pengguna)' $env:TEMP 'File sementara. Yang sedang dipakai dilewati otomatis (normal).'
    if ($script:IsAdmin) {
        $defs += New-Def 'File sementara Windows' (Join-Path $env:SystemRoot 'Temp') 'Folder Temp milik Windows.'
        $defs += New-Def 'Laporan error Windows (WER)' (Join-Path $env:ProgramData 'Microsoft\Windows\WER') 'Laporan crash lama.'
    }
    $defs += New-Def 'Crash dump aplikasi' (Join-Path $LocalApp 'CrashDumps') 'Berkas crash lama.'
    $defs += New-Def 'Cache npm' (Join-Path $LocalApp 'npm-cache') 'Terisi lagi otomatis saat npm install.' @('node', 'npm')
    $defs += New-Def 'Cache pip (Python)' (Join-Path $LocalApp 'pip\Cache') 'Terisi lagi otomatis.' @('python', 'pip')
    $defs += New-Def 'Cache Composer (PHP)' (Join-Path $LocalApp 'Composer') 'Terisi lagi otomatis saat composer install.' @('php', 'composer')
    $defs += New-Def 'Cache NuGet (.NET)' (Join-Path $LocalApp 'NuGet\v3-cache') 'Terisi lagi otomatis.'
    $defs += New-Def 'Cache shader DirectX' (Join-Path $LocalApp 'D3DSCache') 'Dibuat ulang otomatis oleh Windows/game.'
    $defs += New-Def 'Cache shader AMD' (Join-Path $LocalApp 'AMD\DxCache') 'Dibuat ulang otomatis oleh driver AMD.'
    $defs += New-Def 'Sisa unduhan Arduino (staging)' (Join-Path $LocalApp 'Arduino15\staging\packages') 'File zip sisa unduhan board. Diunduh ulang jika perlu.' @('Arduino IDE', 'arduino')
    $defs += New-Def 'Cache HTML Steam' (Join-Path $LocalApp 'Steam\htmlcache') 'Cache tampilan toko Steam.' @('steam', 'steamwebhelper')

    $vs = @()
    foreach ($sub in 'Cache', 'CachedData', 'Code Cache', 'GPUCache', 'logs') { $vs += (Join-Path $RoamApp ('Code\' + $sub)) }
    $defs += New-Def 'Cache VS Code' $vs 'Pengaturan & ekstensi TIDAK terhapus.' @('Code') (Join-Path $RoamApp 'Code')

    $dc = @()
    foreach ($sub in 'Cache', 'Code Cache', 'GPUCache') { $dc += (Join-Path $RoamApp ('discord\' + $sub)) }
    $defs += New-Def 'Cache Discord' $dc 'Cache saja.' @('Discord') (Join-Path $RoamApp 'discord')

    $browsers = @(
        @{ N = 'Chrome'; Root = (Join-Path $LocalApp 'Google\Chrome\User Data'); P = 'chrome' },
        @{ N = 'Edge'; Root = (Join-Path $LocalApp 'Microsoft\Edge\User Data'); P = 'msedge' }
    )
    foreach ($b in $browsers) {
        if (Test-Path -LiteralPath $b.Root) {
            $profiles = @(Get-ChildItem -LiteralPath $b.Root -Directory -Force -ErrorAction SilentlyContinue |
                Where-Object { $_.Name -eq 'Default' -or $_.Name -like 'Profile *' })
            $paths = @()
            foreach ($pr in $profiles) {
                foreach ($sub in 'Cache', 'Code Cache', 'GPUCache') { $paths += (Join-Path $pr.FullName $sub) }
            }
            if ($paths.Count -gt 0) {
                $defs += New-Def ('Cache {0} (semua profil: {1})' -f $b.N, $profiles.Count) $paths 'Cache saja, BUKAN password/cookie/bookmark.' @($b.P) $b.Root
            }
        }
    }

    $driveRoot = $drive + ':\'
    foreach ($tn in @('Temp', 'temp', 'Tmp', 'tmp')) {
        $p = Join-Path $driveRoot $tn
        if (Test-Path -LiteralPath $p -PathType Container) {
            $defs += New-Def ('File sementara di {0}' -f $p) $p 'Folder temp buatan aplikasi/pengguna di drive ini.'
        }
    }

    foreach ($cn in @('WUDownloadCache', 'DeliveryOptimization')) {
        $p = Join-Path $driveRoot $cn
        if (Test-Path -LiteralPath $p -PathType Container) {
            $defs += New-Def ('Cache Windows ({0})' -f $cn) $p 'Cache unduhan update Windows. Dibuat ulang otomatis.'
        }
    }

    $rb = Join-Path $driveRoot '$Recycle.Bin'
    if (Test-Path -LiteralPath $rb -PathType Container) {
        $defs += New-Def ('Recycle Bin (sampah drive {0}:)' -f $drive) $rb 'Sampah Recycle Bin. Setelah dikosongkan tidak bisa dikembalikan.' @() $rb 'RecycleBin'
    }

    $usersRoot = Join-Path $driveRoot 'Users'
    foreach ($u in @(Get-ChildItem -LiteralPath $usersRoot -Directory -Force -ErrorAction SilentlyContinue)) {
        if ($u.Name -in @('Public', 'Default', 'Default User', 'All Users')) { continue }
        $tp = Join-Path $u.FullName 'AppData\Local\Temp'
        if (Test-Path -LiteralPath $tp -PathType Container) {
            $defs += New-Def ('File sementara ({0})' -f $u.Name) $tp 'File sementara pengguna ini.'
        }
        $cd = Join-Path $u.FullName 'AppData\Local\CrashDumps'
        if (Test-Path -LiteralPath $cd -PathType Container) {
            $defs += New-Def ('Crash dump ({0})' -f $u.Name) $cd 'Berkas crash lama.'
        }
    }

    # Hanya lokasi yang benar-benar berada di drive terpilih
    $out = @()
    $seen = New-Object 'System.Collections.Generic.HashSet[string]' ([System.StringComparer]::OrdinalIgnoreCase)
    foreach ($d in $defs) {
        $paths = @()
        foreach ($p in $d.Paths) {
            if (-not $p) { continue }
            $dr = ([System.IO.Path]::GetPathRoot([string]$p)).Substring(0, 1)
            if ($dr -ine $drive) { continue }
            if ($seen.Add([string]$p)) { $paths += $p }
        }
        if ($paths.Count -eq 0) { continue }
        $d.Paths = $paths
        if (-not $d.Root) { $d.Root = $paths[0] }
        $out += $d
    }
    return $out
}

# ---------------------------------------------------------------------
#  Klasifikasi file besar: AMAN / PERIKSA DULU / JANGAN DIHAPUS
# ---------------------------------------------------------------------
$PersonalRx = [regex]::Escape($UserHome) + '\\(Documents|Desktop|Pictures|OneDrive|source|StudioProjects|Herd|Postman|Saved Games|Contacts)\\'
$ProtectRules = @(
    ,@('\\\.vscode\\', 'Ekstensi VS Code (program terpasang)')
    ,@('\\node_modules\\', 'Paket Node terpasang (npm global/proyek)')
    ,@('\\AppData\\Local\\Programs\\', 'Program terpasang. Uninstall lewat Settings > Apps')
    ,@('\\AppData\\Local\\(Discord|Postman|Roblox|Steam|EpicGamesLauncher|Claude[^\\]*|Microsoft|Packages|Google|AMD)\\', 'Data/program terpasang. Uninstall lewat Settings > Apps atau pengaturan aplikasinya')
    ,@('\\AppData\\Roaming\\(npm|Code|discord|Zoom|Python|\.minecraft|\.tlauncher|horizon-launcher|Antigravity[^\\]*)\\', 'Data/pengaturan aplikasi (Minecraft: berisi world save)')
    ,@('\\\.(local|cache|gemini|claude|antigravity|antigravity-ide|config|copilot|ssh|docker|bun|dotnet|arduinoIDE|android|gradle|m2)\\', 'Alat/pengaturan developer')
    ,@($PersonalRx, 'File pribadi/proyek. Hapus manual kalau memang perlu')
)

function Get-FileClass($f) {
    $p = $f.FullName
    $n = $f.Name
    $dir = $f.DirectoryName
    if ($p -match '^[A-Za-z]:\\(Windows|Program Files( \(x86\))?|ProgramData|\$Recycle\.Bin|System Volume Information|Recovery)(\\|$)') {
        return @('PROTECTED', 'Folder sistem/program terpasang di drive ini. Jangan dihapus manual')
    }
    if ($p -match '^[A-Za-z]:\\(WindowsApps|Games|Steam|SteamLibrary|XboxGames|Epic Games|Riot Games|GOG Games|Battle\.net)(\\|$)') {
        return @('PROTECTED', 'Game/aplikasi terpasang di drive ini. Uninstall lewat launcher-nya atau Settings > Apps')
    }
    if ($p -match '^[A-Za-z]:\\(Documents|Desktop|Pictures|Saved Games|Contacts|source|src|StudioProjects|OneDrive)(\\|$)') {
        return @('PROTECTED', 'Folder pribadi/proyek di drive ini. Hapus manual kalau memang perlu')
    }
    if (($dir -ieq ([System.IO.Path]::GetPathRoot($p))) -and ($n -in @('pagefile.sys', 'hiberfil.sys', 'swapfile.sys', 'DumpStack.log.tmp'))) {
        return @('PROTECTED', 'File sistem Windows. Jangan dihapus manual')
    }
    if ($n -match '\.old(\.[0-9a-fA-F]+)?$') { return @('REVIEW', 'Cadangan versi lama program. Biasanya aman, periksa dulu') }
    if ($n -match '\.(exe|msi)(-\d+)?$') {
        if (($dir -ieq $UserHome) -or ($dir -ieq (Join-Path $UserHome 'Downloads')) -or ($dir -match '^[A-Za-z]:\\$') -or ($dir -match '\\Downloads$')) {
            return @('REVIEW', 'Kemungkinan installer. Hapus kalau programnya sudah terpasang')
        }
    }
    if ($p -match '\\CrossDevice\\') { return @('REVIEW', 'Cache sinkronisasi HP (termasuk backup WhatsApp). Periksa dulu') }
    foreach ($r in $ProtectRules) {
        if ($p -match $r[0]) { return @('PROTECTED', $r[1]) }
    }
    if ($n -match '\.(zip|iso|rar|7z|img)$') { return @('REVIEW', 'Arsip/ISO. Hapus kalau sudah tidak dibutuhkan') }
    return @('REVIEW', 'File besar. Periksa isinya sebelum menghapus')
}

function Get-HiddenClass($f) {
    $n = $f.Name
    if ($f.Attributes -band [System.IO.FileAttributes]::System) {
        return @('PROTECTED', 'File tersembunyi + sistem. JANGAN dihapus manual')
    }
    $c = Get-FileClass $f
    if ($c[0] -eq 'PROTECTED') { return @('PROTECTED', 'Tersembunyi. ' + $c[1]) }
    if ($n -match '\.(zip|iso|rar|7z|img)$') { return @('REVIEW', 'File tersembunyi (arsip/ISO). Periksa dulu sebelum menghapus') }
    return @('REVIEW', 'File tersembunyi. Periksa dulu sebelum menghapus')
}

function Get-ProtectedStatic([string]$drive) {
    $driveRoot = $drive + ':\'
    $list = @(
        ,@((Join-Path $driveRoot 'Windows'), 'Sistem Windows. Bersihkan hanya lewat Disk Cleanup / DISM')
        ,@((Join-Path $driveRoot 'Program Files'), 'Program terpasang. Uninstall lewat Settings > Apps')
        ,@((Join-Path $driveRoot 'Program Files (x86)'), 'Program terpasang. Uninstall lewat Settings > Apps')
        ,@((Join-Path $driveRoot 'ProgramData'), 'Data sistem/aplikasi Windows')
        ,@((Join-Path $driveRoot '$Recycle.Bin'), 'Recycle Bin. Kosongkan lewat tombol "Kosongkan Recycle Bin"')
        ,@((Join-Path $driveRoot 'System Volume Information'), 'Titik pemulihan sistem. Kelola lewat System Protection')
        ,@((Join-Path $driveRoot 'Recovery'), 'Data pemulihan sistem Windows')
        ,@((Join-Path $driveRoot 'WindowsApps'), 'Aplikasi Microsoft Store/Xbox (terkunci). Uninstall lewat Settings > Apps')
        ,@((Join-Path $driveRoot 'Games'), 'Game terpasang. Uninstall lewat launcher-nya')
        ,@((Join-Path $driveRoot 'Steam'), 'Instalasi Steam. Kelola lewat Steam')
        ,@((Join-Path $driveRoot 'SteamLibrary'), 'Library game Steam. Uninstall lewat Steam')
        ,@((Join-Path $driveRoot 'XboxGames'), 'Game Xbox. Uninstall lewat Xbox app')
        ,@((Join-Path $driveRoot 'Epic Games'), 'Game Epic. Uninstall lewat Epic Games Launcher')
        ,@((Join-Path $driveRoot 'Riot Games'), 'Game Riot. Uninstall lewat Riot Client')
        ,@((Join-Path $driveRoot 'GOG Games'), 'Game GOG. Uninstall lewat GOG Galaxy')
        ,@((Join-Path $driveRoot 'Battle.net'), 'Game Blizzard. Uninstall lewat Battle.net')
        ,@((Join-Path $driveRoot 'Documents'), 'Dokumen pribadi')
        ,@((Join-Path $driveRoot 'Desktop'), 'Desktop pribadi')
        ,@((Join-Path $driveRoot 'Pictures'), 'Foto pribadi')
        ,@((Join-Path $driveRoot 'Saved Games'), 'Save game pribadi')
        ,@((Join-Path $driveRoot 'Contacts'), 'Kontak pribadi')
        ,@((Join-Path $driveRoot 'source'), 'Proyek kode')
        ,@((Join-Path $driveRoot 'src'), 'Proyek kode')
        ,@((Join-Path $driveRoot 'StudioProjects'), 'Proyek Android Studio')
        ,@((Join-Path $driveRoot 'OneDrive'), 'File OneDrive')
        ,@((Join-Path $env:ProgramFiles 'WindowsApps'), 'Aplikasi Microsoft Store (terkunci). Uninstall lewat Settings')
        ,@((Join-Path $env:ProgramData 'Microsoft'), 'Data sistem Windows dan Defender')
        ,@((Join-Path $UserHome '.vscode\extensions'), 'Ekstensi VS Code')
        ,@((Join-Path $RoamApp 'Code\User'), 'Pengaturan & snippet VS Code')
        ,@((Join-Path $UserHome '.ssh'), 'Kunci SSH')
        ,@((Join-Path $UserHome 'Documents'), 'Dokumen pribadi')
        ,@((Join-Path $UserHome 'Desktop'), 'Desktop pribadi')
        ,@((Join-Path $UserHome 'Pictures'), 'Foto pribadi')
        ,@((Join-Path $UserHome 'OneDrive'), 'File OneDrive')
        ,@((Join-Path $UserHome 'source'), 'Proyek kode')
        ,@((Join-Path $UserHome 'StudioProjects'), 'Proyek Android Studio')
        ,@((Join-Path $LocalApp 'Google\Chrome\User Data'), 'Profil Chrome: login, bookmark, data situs. Hapus lewat pengaturan Chrome')
        ,@((Join-Path $RoamApp '.minecraft'), 'World save Minecraft')
    )
    $out = @()
    $seen = New-Object 'System.Collections.Generic.HashSet[string]' ([System.StringComparer]::OrdinalIgnoreCase)
    foreach ($x in $list) {
        if (-not $x[0]) { continue }
        if (-not $seen.Add([string]$x[0])) { continue }
        if (-not (Test-Path -LiteralPath $x[0] -PathType Container)) { continue }
        if (([System.IO.Path]::GetPathRoot([string]$x[0])).Substring(0, 1) -ine $drive) { continue }
        $out += New-Entry 'PROTECTED' (Split-Path $x[0] -Leaf) $x[0] @($x[0]) 'None' 0 $x[1]
    }
    foreach ($fn in 'hiberfil.sys', 'pagefile.sys', 'swapfile.sys', 'DumpStack.log.tmp') {
        $fp = Join-Path $driveRoot $fn
        $it = Get-Item -LiteralPath $fp -Force -ErrorAction SilentlyContinue
        if ($it) {
            $note = 'File sistem Windows. Jangan dihapus'
            if ($fn -eq 'hiberfil.sys') { $note = 'File hibernate. Perkecil/matikan lewat: powercfg /h off (PowerShell Admin)' }
            elseif ($fn -eq 'pagefile.sys') { $note = 'Pagefile (memori virtual). Atur lewat System Properties > Advanced' }
            $out += New-Entry 'PROTECTED' $fn $fp @($fp) 'None' $it.Length $note
        }
    }
    return $out
}

# ---------------------------------------------------------------------
#  Pengaman penghapusan (lapis kedua, di luar daftar scan)
# ---------------------------------------------------------------------
function Test-Blocked([string]$p) {
    try { $full = [System.IO.Path]::GetFullPath($p).TrimEnd('\') } catch { return $true }
    if ($full.Length -le 3) { return $true }
    if ($full -ieq $UserHome) { return $true }
    $win = $env:SystemRoot.TrimEnd('\')
    $allowed = @((Join-Path $win 'Temp'), (Join-Path $env:ProgramData 'Microsoft\Windows\WER'))
    foreach ($dl in $script:Drives) { $allowed += (Join-Path ($dl + ':\') 'Windows\Temp') }
    foreach ($a in $allowed) {
        if (($full -ieq $a) -or $full.StartsWith($a + '\', [System.StringComparison]::OrdinalIgnoreCase)) { return $false }
    }
    $blocked = @(
        $win, $env:ProgramFiles, ${env:ProgramFiles(x86)}, (Join-Path $env:ProgramData 'Microsoft'),
        (Join-Path $UserHome 'Documents'), (Join-Path $UserHome 'Desktop'), (Join-Path $UserHome 'Pictures'),
        (Join-Path $UserHome 'OneDrive'), (Join-Path $UserHome 'source'), (Join-Path $UserHome 'StudioProjects'),
        (Join-Path $UserHome '.ssh'), (Join-Path $UserHome '.vscode\extensions'), (Join-Path $RoamApp 'Code\User'),
        (Join-Path $LocalApp 'Google\Chrome\User Data\Default\Login Data')
    )
    foreach ($dl in $script:Drives) {
        $r = $dl + ':\'
        $blocked += @(
            (Join-Path $r 'Windows'), (Join-Path $r 'Program Files'), (Join-Path $r 'Program Files (x86)'),
            (Join-Path $r 'ProgramData'), (Join-Path $r '$Recycle.Bin'),
            (Join-Path $r 'System Volume Information'), (Join-Path $r 'Recovery')
        )
        foreach ($nm in 'WindowsApps', 'Games', 'Steam', 'SteamLibrary', 'XboxGames', 'Epic Games', 'Riot Games', 'GOG Games', 'Battle.net',
            'Documents', 'Desktop', 'Pictures', 'Saved Games', 'Contacts', 'source', 'src', 'StudioProjects', 'OneDrive') {
            $blocked += (Join-Path $r $nm)
        }
        foreach ($fn in 'pagefile.sys', 'hiberfil.sys', 'swapfile.sys', 'DumpStack.log.tmp') {
            $blocked += (Join-Path $r $fn)
        }
    }
    foreach ($b in $blocked) {
        if ([string]::IsNullOrEmpty($b)) { continue }
        if (($full -ieq $b) -or $full.StartsWith($b + '\', [System.StringComparison]::OrdinalIgnoreCase)) { return $true }
    }
    return $false
}

# Hapus isi folder per-file. File terkunci dilewati, sisanya tetap terhapus.
function Remove-Contents([string]$root, $res) {
    if (-not (Test-Path -LiteralPath $root -PathType Container)) { return }
    $dirs = New-Object System.Collections.ArrayList
    $stack = New-Object System.Collections.Generic.Stack[string]
    $stack.Push($root)
    $tick = 0
    while ($stack.Count -gt 0) {
        $d = $stack.Pop()
        [void]$dirs.Add($d)
        $tick++
        if (($tick % 15) -eq 0) { Pump }
        try {
            $di = New-Object System.IO.DirectoryInfo($d)
            foreach ($f in @($di.GetFiles())) {
                try {
                    $len = $f.Length
                    if ($f.IsReadOnly) { $f.IsReadOnly = $false }
                    $f.Delete()
                    $res.Freed += $len
                    $res.Deleted++
                } catch {
                    $res.Failed++
                    if ($res.FailedSample.Count -lt 8) { [void]$res.FailedSample.Add($f.FullName) }
                }
            }
            foreach ($s in @($di.GetDirectories())) {
                if ($s.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { continue }
                $stack.Push($s.FullName)
            }
        } catch { $res.Failed++ }
    }
    for ($i = $dirs.Count - 1; $i -ge 1; $i--) {
        try { [System.IO.Directory]::Delete([string]$dirs[$i]) } catch {}
    }
}

function Remove-Target($it, [bool]$simulate, [bool]$recycle) {
    $res = @{ Freed = [int64]0; Failed = 0; Deleted = 0; FailedSample = (New-Object System.Collections.ArrayList); Msg = ''; Blockers = @() }
    if ($it.Status -eq 'PROTECTED') { $res.Msg = 'DIBLOKIR (terlindungi)'; return $res }
    if ($it.Mode -ne 'RecycleBin') {
        foreach ($p in $it.Paths) {
            if (Test-Blocked $p) { $res.Msg = 'DIBLOKIR (path terlindungi)'; return $res }
        }
    }
    $running = @(Get-RunningProcs $it.Procs)
    if ($running.Count -gt 0) {
        $res.Blockers = $running
        $res.Msg = 'DILEWATI (aplikasi terbuka: ' + ($running -join ', ') + ')'
        return $res
    }
    if ($it.Mode -eq 'Contents') {
        if ($simulate) { $res.Freed = $it.Size; $res.Msg = 'simulasi'; return $res }
        foreach ($p in $it.Paths) { Remove-Contents $p $res }
        $res.Msg = ('dibersihkan ({0} file)' -f $res.Deleted)
        if ($res.Failed -gt 0) { $res.Msg += (', {0} file sedang dipakai dilewati' -f $res.Failed) }
    }
    elseif ($it.Mode -eq 'RecycleBin') {
        if ($simulate) { $res.Freed = $it.Size; $res.Msg = 'simulasi'; return $res }
        $dl = ([string]$it.Paths[0]).Substring(0, 1)
        try {
            Clear-RecycleBin -DriveLetter ([char]$dl) -Force -ErrorAction Stop
            $res.Freed = $it.Size
            $res.Msg = 'Recycle Bin dikosongkan'
        } catch { $res.Msg = 'Recycle Bin sudah kosong atau gagal dikosongkan' }
    }
    elseif ($it.Mode -eq 'File') {
        $fp = $it.Paths[0]
        if (-not (Test-Path -LiteralPath $fp -PathType Leaf)) { $res.Msg = 'tidak ditemukan'; return $res }
        if ($simulate) { $res.Freed = $it.Size; $res.Msg = 'simulasi'; return $res }
        try {
            if ($recycle) {
                [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($fp, 'AllDialogs', 'SendToRecycleBin')
                $res.Msg = 'dipindah ke Recycle Bin'
            } else {
                Remove-Item -LiteralPath $fp -Force -ErrorAction Stop
                $res.Freed = $it.Size
                $res.Msg = 'dihapus permanen'
            }
        } catch { $res.Failed++; $res.Msg = 'GAGAL (file dipakai atau butuh izin)' }
    }
    return $res
}

# ---------------------------------------------------------------------
#  Dashboard Analitik Terintegrasi
# ---------------------------------------------------------------------
function Show-GuiDashboard {
    $dash = New-Object System.Windows.Forms.Form
    $dash.Text = 'Storage Cleaner Pro - Dashboard'
    $dash.Size = New-Object System.Drawing.Size(1200, 800)
    $dash.StartPosition = 'CenterParent'
    $dash.BackColor = [System.Drawing.Color]::FromArgb(249, 249, 248)
    $dash.Font = New-Object System.Drawing.Font('Segoe UI', 9)

    # Header Panel
    $headerPanel = New-Object System.Windows.Forms.Panel
    $headerPanel.BackColor = [System.Drawing.Color]::FromArgb(255, 255, 255)
    $headerPanel.Height = 70
    $headerPanel.Dock = 'Top'
    $headerPanel.BorderStyle = 'FixedSingle'
    $dash.Controls.Add($headerPanel)

    $titleLbl = New-Object System.Windows.Forms.Label
    $titleLbl.Text = 'Storage Cleaner Pro — Analitik & Pembersih Aman'
    $titleLbl.Font = New-Object System.Drawing.Font('Segoe UI', 14, [System.Drawing.FontStyle]::Bold)
    $titleLbl.ForeColor = [System.Drawing.Color]::FromArgb(0, 101, 44)
    $titleLbl.AutoSize = $true
    $titleLbl.Location = New-Object System.Drawing.Point(15, 15)
    $headerPanel.Controls.Add($titleLbl)

    $subtitleLbl = New-Object System.Windows.Forms.Label
    $subtitleLbl.Text = 'Pantau dan kelola penyimpanan disk Anda dengan mudah'
    $subtitleLbl.Font = New-Object System.Drawing.Font('Segoe UI', 9)
    $subtitleLbl.ForeColor = [System.Drawing.Color]::FromArgb(100, 100, 100)
    $subtitleLbl.AutoSize = $true
    $subtitleLbl.Location = New-Object System.Drawing.Point(15, 40)
    $headerPanel.Controls.Add($subtitleLbl)

    $rescanBtn = New-Object System.Windows.Forms.Button
    $rescanBtn.Text = '⟲ Pindai Ulang'
    $rescanBtn.Location = New-Object System.Drawing.Point(1070, 20)
    $rescanBtn.Size = New-Object System.Drawing.Size(100, 35)
    $rescanBtn.BackColor = [System.Drawing.Color]::FromArgb(0, 101, 44)
    $rescanBtn.ForeColor = [System.Drawing.Color]::White
    $rescanBtn.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
    $headerPanel.Controls.Add($rescanBtn)

    # Main Content Panel
    $contentPanel = New-Object System.Windows.Forms.Panel
    $contentPanel.Dock = 'Fill'
    $contentPanel.AutoScroll = $true
    $contentPanel.Padding = New-Object System.Windows.Forms.Padding(15)
    $dash.Controls.Add($contentPanel)

    # Drive Summary Section
    $y = 15
    $driveLbl = New-Object System.Windows.Forms.Label
    $driveLbl.Text = 'Ringkasan Penyimpanan'
    $driveLbl.Font = New-Object System.Drawing.Font('Segoe UI', 12, [System.Drawing.FontStyle]::Bold)
    $driveLbl.Location = New-Object System.Drawing.Point(15, $y)
    $driveLbl.AutoSize = $true
    $contentPanel.Controls.Add($driveLbl)
    $y += 35

    # Drive C: Card
    foreach ($dl in @('C', 'D')) {
        try {
            $di = New-Object System.IO.DriveInfo($dl + ':\')
            $total = $di.TotalSize
            $free = $di.AvailableFreeSpace
            $used = $total - $free
            $pct = [math]::Round(($used / $total) * 100, 1)

            $card = New-Object System.Windows.Forms.GroupBox
            $card.Text = "Drive $($dl): - $(Format-Size $total) (Terpakai: $($pct)%)"
            $card.Location = New-Object System.Drawing.Point(15, $y)
            $card.Size = New-Object System.Drawing.Size(530, 90)
            $card.Font = New-Object System.Drawing.Font('Segoe UI', 9)
            $contentPanel.Controls.Add($card)

            $pb = New-Object System.Windows.Forms.ProgressBar
            $pb.Location = New-Object System.Drawing.Point(10, 25)
            $pb.Size = New-Object System.Drawing.Size(500, 20)
            $pb.Value = [int]$pct
            $pb.ForeColor = if ($pct -gt 80) { [System.Drawing.Color]::FromArgb(255, 100, 0) } else { [System.Drawing.Color]::FromArgb(21, 128, 61) }
            $card.Controls.Add($pb)

            $infoLbl = New-Object System.Windows.Forms.Label
            $infoLbl.Text = "Terpakai: $(Format-Size $used) | Kosong: $(Format-Size $free)"
            $infoLbl.Location = New-Object System.Drawing.Point(10, 50)
            $infoLbl.AutoSize = $true
            $infoLbl.Font = New-Object System.Drawing.Font('Segoe UI', 8)
            $infoLbl.ForeColor = [System.Drawing.Color]::DarkGray
            $card.Controls.Add($infoLbl)

            $statusLbl = New-Object System.Windows.Forms.Label
            $statusLbl.Text = if ($pct -gt 80) { '⚠ Waspada' } else { '✓ Aman' }
            $statusLbl.Location = New-Object System.Drawing.Point(400, 50)
            $statusLbl.AutoSize = $true
            $statusLbl.Font = New-Object System.Drawing.Font('Segoe UI', 8, [System.Drawing.FontStyle]::Bold)
            $statusLbl.ForeColor = if ($pct -gt 80) { [System.Drawing.Color]::FromArgb(255, 100, 0) } else { [System.Drawing.Color]::FromArgb(21, 128, 61) }
            $card.Controls.Add($statusLbl)

            $y += 110
        } catch {}
    }

    # File Terbesar Section
    $fileLbl = New-Object System.Windows.Forms.Label
    $fileLbl.Text = 'File & Folder Terbesar (Pilih untuk Pembersihan)'
    $fileLbl.Font = New-Object System.Drawing.Font('Segoe UI', 12, [System.Drawing.FontStyle]::Bold)
    $fileLbl.Location = New-Object System.Drawing.Point(15, $y)
    $fileLbl.AutoSize = $true
    $contentPanel.Controls.Add($fileLbl)
    $y += 35

    # Search Box
    $searchBox = New-Object System.Windows.Forms.TextBox
    $searchBox.Location = New-Object System.Drawing.Point(15, $y)
    $searchBox.Size = New-Object System.Drawing.Size(1140, 25)
    $searchBox.PlaceholderText = 'Cari file atau folder...'
    $contentPanel.Controls.Add($searchBox)
    $y += 35

    # DataGridView untuk File Terbesar
    $grid = New-Object System.Windows.Forms.DataGridView
    $grid.Location = New-Object System.Drawing.Point(15, $y)
    $grid.Size = New-Object System.Drawing.Size(1140, 350)
    $grid.AllowUserToAddRows = $false
    $grid.AllowUserToDeleteRows = $false
    $grid.ReadOnly = $false
    $grid.AutoSizeColumnsMode = 'Fill'
    $grid.RowHeadersVisible = $false
    $grid.BackgroundColor = [System.Drawing.Color]::White
    $grid.GridColor = [System.Drawing.Color]::LightGray
    $contentPanel.Controls.Add($grid)

    # Add columns
    $col0 = New-Object System.Windows.Forms.DataGridViewCheckBoxColumn
    $col0.Name = 'Pilih'
    $col0.Width = 50
    $grid.Columns.Add($col0) | Out-Null

    $col1 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col1.Name = 'File/Folder'
    $col1.Width = 300
    $grid.Columns.Add($col1) | Out-Null

    $col2 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col2.Name = 'Lokasi'
    $col2.Width = 450
    $grid.Columns.Add($col2) | Out-Null

    $col3 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col3.Name = 'Ukuran'
    $col3.Width = 120
    $grid.Columns.Add($col3) | Out-Null

    # Status Label
    $statusMsg = New-Object System.Windows.Forms.Label
    $statusMsg.Text = 'Klik tombol "Pindai Ulang" untuk memulai scan file besar...'
    $statusMsg.Location = New-Object System.Drawing.Point(15, $y + 360)
    $statusMsg.AutoSize = $true
    $statusMsg.ForeColor = [System.Drawing.Color]::DarkGray
    $contentPanel.Controls.Add($statusMsg)

    # Action Buttons Panel
    $actionPanel = New-Object System.Windows.Forms.Panel
    $actionPanel.Dock = 'Bottom'
    $actionPanel.Height = 60
    $actionPanel.BackColor = [System.Drawing.Color]::FromArgb(249, 249, 248)
    $actionPanel.BorderStyle = 'FixedSingle'
    $dash.Controls.Add($actionPanel)

    $selectionLbl = New-Object System.Windows.Forms.Label
    $selectionLbl.Text = 'Terpilih: 0 item (0 B)'
    $selectionLbl.Location = New-Object System.Drawing.Point(15, 15)
    $selectionLbl.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
    $selectionLbl.AutoSize = $true
    $actionPanel.Controls.Add($selectionLbl)

    $btnReview = New-Object System.Windows.Forms.Button
    $btnReview.Text = 'Tinjau'
    $btnReview.Location = New-Object System.Drawing.Point(850, 10)
    $btnReview.Size = New-Object System.Drawing.Size(80, 35)
    $actionPanel.Controls.Add($btnReview)

    $btnRecycle = New-Object System.Windows.Forms.Button
    $btnRecycle.Text = 'Recycle Bin'
    $btnRecycle.Location = New-Object System.Drawing.Point(940, 10)
    $btnRecycle.Size = New-Object System.Drawing.Size(100, 35)
    $btnRecycle.BackColor = [System.Drawing.Color]::FromArgb(0, 101, 44)
    $btnRecycle.ForeColor = [System.Drawing.Color]::White
    $actionPanel.Controls.Add($btnRecycle)

    $btnDelete = New-Object System.Windows.Forms.Button
    $btnDelete.Text = 'Hapus'
    $btnDelete.Location = New-Object System.Drawing.Point(1050, 10)
    $btnDelete.Size = New-Object System.Drawing.Size(100, 35)
    $btnDelete.BackColor = [System.Drawing.Color]::FromArgb(186, 26, 26)
    $btnDelete.ForeColor = [System.Drawing.Color]::White
    $actionPanel.Controls.Add($btnDelete)

    # Function untuk update selection summary
    function Update-Selection {
        $count = 0
        $totalSize = [long]0
        foreach ($row in $grid.Rows) {
            if ($row.Cells[0].Value) {
                $count++
                $totalSize += [long]$row.Tag
            }
        }
        $selectionLbl.Text = "Terpilih: $count item ($(Format-Size $totalSize))"
        $btnRecycle.Enabled = ($count -gt 0)
        $btnDelete.Enabled = ($count -gt 0)
    }

    # Rescan button click
    $rescanBtn.Add_Click({
        $statusMsg.ForeColor = [System.Drawing.Color]::Orange
        $statusMsg.Text = 'Sedang memindai file besar (C:\ dan D:\), mohon tunggu...'
        Pump

        $grid.Rows.Clear()
        $allFiles = New-Object System.Collections.ArrayList
        $roots = @('C:\Users', 'C:\ProgramData', 'C:\Program Files', 'C:\Program Files (x86)', 'D:\')
        
        foreach ($r in $roots) {
            if (Test-Path -LiteralPath $r) {
                $files = Find-LargeFiles $r (200MB) $script:SkipTop
                foreach ($f in $files) { [void]$allFiles.Add($f) }
                Pump
            }
        }

        $top30 = @($allFiles | Sort-Object Length -Descending | Select-Object -First 30)
        foreach ($f in $top30) {
            $row = $grid.Rows.Add($false, $f.Name, $f.DirectoryName, (Format-Size $f.Length))
            $row.Tag = $f.Length
        }
        
        $statusMsg.ForeColor = [System.Drawing.Color]::FromArgb(21, 128, 61)
        $statusMsg.Text = "Scan selesai. Ditemukan $($top30.Count) file besar."
        Update-Selection
    })

    # Grid cell value changed
    $grid.Add_CellValueChanged({
        Update-Selection
    })

    # Search functionality
    $searchBox.Add_TextChanged({
        $query = $searchBox.Text.ToLower()
        foreach ($row in $grid.Rows) {
            $visible = [string]::IsNullOrEmpty($query) -or `
                       $row.Cells[1].Value.ToString().ToLower().Contains($query) -or `
                       $row.Cells[2].Value.ToString().ToLower().Contains($query)
            $row.Visible = $visible
        }
    })

    # Delete action
    $btnDelete.Add_Click({
        $selected = @()
        foreach ($row in $grid.Rows) {
            if ($row.Cells[0].Value) {
                $selected += $row
            }
        }

        if ($selected.Count -eq 0) {
            [System.Windows.Forms.MessageBox]::Show('Tidak ada file yang dipilih.', 'Info', [System.Windows.Forms.MessageBoxButtons]::OK)
            return
        }

        $result = [System.Windows.Forms.MessageBox]::Show(
            "Yakin ingin menghapus $($selected.Count) item?`nTindakan ini tidak dapat dibatalkan.",
            'Konfirmasi Penghapusan',
            [System.Windows.Forms.MessageBoxButtons]::YesNo,
            [System.Windows.Forms.MessageBoxIcon]::Warning
        )

        if ($result -eq 'Yes') {
            $deleted = 0
            foreach ($row in $selected) {
                $path = $row.Cells[2].Value + '\' + $row.Cells[1].Value
                try {
                    Remove-Item -LiteralPath $path -Recurse -Force -ErrorAction SilentlyContinue
                    $deleted++
                } catch {}
            }
            [System.Windows.Forms.MessageBox]::Show("Berhasil menghapus $deleted item.", 'Selesai', [System.Windows.Forms.MessageBoxButtons]::OK)
            $rescanBtn.PerformClick()
        }
    })

    # Recycle action
    $btnRecycle.Add_Click({
        $selected = @()
        foreach ($row in $grid.Rows) {
            if ($row.Cells[0].Value) {
                $selected += $row
            }
        }

        if ($selected.Count -eq 0) {
            [System.Windows.Forms.MessageBox]::Show('Tidak ada file yang dipilih.', 'Info', [System.Windows.Forms.MessageBoxButtons]::OK)
            return
        }

        $result = [System.Windows.Forms.MessageBox]::Show(
            "Pindahkan $($selected.Count) item ke Recycle Bin? (Bisa dikembalikan)",
            'Konfirmasi',
            [System.Windows.Forms.MessageBoxButtons]::YesNo,
            [System.Windows.Forms.MessageBoxIcon]::Question
        )

        if ($result -eq 'Yes') {
            $moved = 0
            foreach ($row in $selected) {
                $path = $row.Cells[2].Value + '\' + $row.Cells[1].Value
                try {
                    [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($path, 'AllDialogs', 'SendToRecycleBin')
                    $moved++
                } catch {}
            }
            [System.Windows.Forms.MessageBox]::Show("Berhasil memindahkan $moved item ke Recycle Bin.", 'Selesai', [System.Windows.Forms.MessageBoxButtons]::OK)
            $rescanBtn.PerformClick()
        }
    })

    [void]$dash.ShowDialog()
}



# ---------------------------------------------------------------------
#  Menutup aplikasi yang memblokir (opsional)
# ---------------------------------------------------------------------
function Get-AncestorIds {
    $ids = @($PID)
    $cur = $PID
    for ($i = 0; $i -lt 10; $i++) {
        $p = Get-CimInstance Win32_Process -Filter ('ProcessId=' + $cur) -ErrorAction SilentlyContinue
        if ((-not $p) -or (-not $p.ParentProcessId)) { break }
        $cur = [int]$p.ParentProcessId
        $ids += $cur
    }
    return $ids
}

function Get-Blockers($entries) {
    $names = @()
    foreach ($e in $entries) {
        foreach ($n in $e.Procs) {
            if (($script:CloseAllow -contains $n) -and (Get-Process -Name $n -ErrorAction SilentlyContinue)) { $names += $n }
        }
    }
    return @($names | Select-Object -Unique)
}

function Stop-BlockingApps($names) {
    $result = @{ Closed = @(); Kept = @() }
    $anc = Get-AncestorIds
    foreach ($n in $names) {
        if ($script:CloseAllow -notcontains $n) { continue }
        $procs = @(Get-Process -Name $n -ErrorAction SilentlyContinue)
        if ($procs.Count -eq 0) { continue }
        $mine = @($procs | Where-Object { $anc -contains $_.Id })
        if ($mine.Count -gt 0) { $result.Kept += $n; continue }
        foreach ($p in $procs) { try { [void]$p.CloseMainWindow() } catch {} }
        $t = 0
        while (($t -lt 8) -and (@(Get-Process -Name $n -ErrorAction SilentlyContinue).Count -gt 0)) {
            Start-Sleep -Milliseconds 500
            $t++
            Pump
        }
        foreach ($p in @(Get-Process -Name $n -ErrorAction SilentlyContinue)) { try { $p.Kill() } catch {} }
        Start-Sleep -Milliseconds 700
        $result.Closed += $n
    }
    return $result
}

# ---------------------------------------------------------------------
#  Antarmuka
# ---------------------------------------------------------------------
$form = New-Object System.Windows.Forms.Form
$form.Text = 'BersihDisk GUI - Pemindai dan Pembersih Disk Aman'
$form.Size = New-Object System.Drawing.Size(1150, 790)
$form.StartPosition = 'CenterScreen'
$form.MinimumSize = New-Object System.Drawing.Size(1000, 650)
$form.Font = New-Object System.Drawing.Font('Segoe UI', 9)

$lblFree = New-Object System.Windows.Forms.Label
$lblFree.Location = New-Object System.Drawing.Point(12, 10)
$lblFree.Size = New-Object System.Drawing.Size(680, 22)
$lblFree.Font = New-Object System.Drawing.Font('Segoe UI', 11, [System.Drawing.FontStyle]::Bold)
$form.Controls.Add($lblFree)

$lblDrive = New-Object System.Windows.Forms.Label
$lblDrive.Text = 'Drive:'
$lblDrive.Location = New-Object System.Drawing.Point(724, 12)
$lblDrive.Size = New-Object System.Drawing.Size(46, 20)
$lblDrive.Anchor = 'Top,Right'
$form.Controls.Add($lblDrive)

$cboDrive = New-Object System.Windows.Forms.ComboBox
$cboDrive.DropDownStyle = 'DropDownList'
$cboDrive.Location = New-Object System.Drawing.Point(772, 8)
$cboDrive.Size = New-Object System.Drawing.Size(115, 24)
$cboDrive.Anchor = 'Top,Right'
foreach ($dl in $script:Drives) {
    $lblItem = $dl + ':'
    if ($dl -ieq $env:SystemDrive.Substring(0, 1)) { $lblItem += ' (Windows)' }
    [void]$cboDrive.Items.Add($lblItem)
}
for ($ci = 0; $ci -lt $cboDrive.Items.Count; $ci++) {
    if (([string]$cboDrive.Items[$ci]).StartsWith($script:TargetDrive + ':')) { $cboDrive.SelectedIndex = $ci; break }
}
if ($cboDrive.SelectedIndex -lt 0 -and $cboDrive.Items.Count -gt 0) { $cboDrive.SelectedIndex = 0 }
if ($cboDrive.SelectedIndex -ge 0) { $script:TargetDrive = ([string]$cboDrive.SelectedItem).Substring(0, 1) }
$form.Controls.Add($cboDrive)

$lblAdmin = New-Object System.Windows.Forms.Label
$lblAdmin.UseMnemonic = $false
$lblAdmin.Location = New-Object System.Drawing.Point(12, 34)
$lblAdmin.Size = New-Object System.Drawing.Size(930, 20)
$lblAdmin.Anchor = 'Top,Left,Right'
if ($script:IsAdmin) {
    $lblAdmin.Text = 'Mode Administrator: Temp Windows dan laporan error di drive terpilih ikut dipindai.'
    $lblAdmin.ForeColor = [System.Drawing.Color]::DarkGreen
} else {
    $lblAdmin.Text = 'Mode biasa. Untuk menyertakan folder Temp Windows, jalankan sebagai Administrator.'
    $lblAdmin.ForeColor = [System.Drawing.Color]::DimGray
}
$form.Controls.Add($lblAdmin)

$btnAdmin = New-Object System.Windows.Forms.Button
$btnAdmin.Text = 'Jalankan sebagai Admin'
$btnAdmin.Location = New-Object System.Drawing.Point(962, 30)
$btnAdmin.Size = New-Object System.Drawing.Size(160, 26)
$btnAdmin.Anchor = 'Top,Right'
if ($script:IsAdmin) { $btnAdmin.Visible = $false }
$form.Controls.Add($btnAdmin)

$btnScan = New-Object System.Windows.Forms.Button
$btnScan.Text = '1. Scan'
$btnScan.Location = New-Object System.Drawing.Point(12, 62)
$btnScan.Size = New-Object System.Drawing.Size(100, 32)
$btnScan.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$form.Controls.Add($btnScan)

$btnDashboard = New-Object System.Windows.Forms.Button
$btnDashboard.Text = 'Dashboard'
$btnDashboard.Location = New-Object System.Drawing.Point(118, 62)
$btnDashboard.Size = New-Object System.Drawing.Size(140, 32)
$btnDashboard.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
$btnDashboard.Add_Click({ Show-GuiDashboard })
$form.Controls.Add($btnDashboard)

$chkLarge = New-Object System.Windows.Forms.CheckBox
$chkLarge.Text = 'Cari file besar (min)'
$chkLarge.Checked = $true
$chkLarge.Location = New-Object System.Drawing.Point(268, 67)
$chkLarge.Size = New-Object System.Drawing.Size(160, 22)
$form.Controls.Add($chkLarge)

$numMB = New-Object System.Windows.Forms.NumericUpDown
$numMB.Minimum = 50
$numMB.Maximum = 5000
$numMB.Value = 200
$numMB.Increment = 50
$numMB.Location = New-Object System.Drawing.Point(430, 65)
$numMB.Size = New-Object System.Drawing.Size(65, 24)
$form.Controls.Add($numMB)

$lblMB = New-Object System.Windows.Forms.Label
$lblMB.Text = 'MB'
$lblMB.Location = New-Object System.Drawing.Point(500, 68)
$lblMB.Size = New-Object System.Drawing.Size(30, 20)
$form.Controls.Add($lblMB)

$chkHidden = New-Object System.Windows.Forms.CheckBox
$chkHidden.Text = 'Scan mendalam: deteksi file tersembunyi besar (batas MB di atas)'
$chkHidden.Checked = $false
$chkHidden.Location = New-Object System.Drawing.Point(268, 92)
$chkHidden.Size = New-Object System.Drawing.Size(550, 22)
$form.Controls.Add($chkHidden)

$lv = New-Object System.Windows.Forms.ListView
$lv.View = 'Details'
$lv.FullRowSelect = $true
$lv.GridLines = $true
$lv.CheckBoxes = $true
$lv.ShowGroups = $true
$lv.HideSelection = $false
$lv.Location = New-Object System.Drawing.Point(12, 114)
$lv.Size = New-Object System.Drawing.Size(1110, 448)
$lv.Anchor = 'Top,Bottom,Left,Right'
[void]$lv.Columns.Add('Nama', 250)
[void]$lv.Columns.Add('Status', 110)
[void]$lv.Columns.Add('Ukuran', 85)
[void]$lv.Columns.Add('Keterangan', 320)
[void]$lv.Columns.Add('Lokasi', 330)
$grpSafe = New-Object System.Windows.Forms.ListViewGroup('AMAN dihapus (cache dan sisa, dibuat ulang otomatis)')
$grpHidden = New-Object System.Windows.Forms.ListViewGroup('TERSEMBUNYI - PERIKSA DULU (hasil scan mendalam)')
$grpReview = New-Object System.Windows.Forms.ListViewGroup('PERIKSA DULU (hapus hanya jika Anda yakin)')
$grpProt = New-Object System.Windows.Forms.ListViewGroup('JANGAN DIHAPUS (tidak bisa dicentang)')
[void]$lv.Groups.Add($grpSafe)
[void]$lv.Groups.Add($grpHidden)
[void]$lv.Groups.Add($grpReview)
[void]$lv.Groups.Add($grpProt)
$form.Controls.Add($lv)

$lblTotal = New-Object System.Windows.Forms.Label
$lblTotal.UseMnemonic = $false
$lblTotal.Location = New-Object System.Drawing.Point(12, 570)
$lblTotal.Size = New-Object System.Drawing.Size(700, 22)
$lblTotal.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$lblTotal.Anchor = 'Bottom,Left'
$lblTotal.Text = 'Dipilih: 0 item (0 B)'
$form.Controls.Add($lblTotal)

$btnSelSafe = New-Object System.Windows.Forms.Button
$btnSelSafe.Text = 'Centang semua AMAN'
$btnSelSafe.Location = New-Object System.Drawing.Point(12, 598)
$btnSelSafe.Size = New-Object System.Drawing.Size(150, 30)
$btnSelSafe.Anchor = 'Bottom,Left'
$form.Controls.Add($btnSelSafe)

$btnClear = New-Object System.Windows.Forms.Button
$btnClear.Text = 'Hapus semua centang'
$btnClear.Location = New-Object System.Drawing.Point(170, 598)
$btnClear.Size = New-Object System.Drawing.Size(150, 30)
$btnClear.Anchor = 'Bottom,Left'
$form.Controls.Add($btnClear)

$btnBin = New-Object System.Windows.Forms.Button
$btnBin.Text = 'Kosongkan Recycle Bin ' + ($script:TargetDrive + ':')
$btnBin.Location = New-Object System.Drawing.Point(328, 598)
$btnBin.Size = New-Object System.Drawing.Size(170, 30)
$btnBin.Anchor = 'Bottom,Left'
$form.Controls.Add($btnBin)

$chkSim = New-Object System.Windows.Forms.CheckBox
$chkSim.Text = 'MODE SIMULASI (aman: tidak menghapus apa pun). Hapus centang ini untuk benar-benar menghapus.'
$chkSim.Checked = $true
$chkSim.ForeColor = [System.Drawing.Color]::Firebrick
$chkSim.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
$chkSim.Location = New-Object System.Drawing.Point(12, 636)
$chkSim.Size = New-Object System.Drawing.Size(760, 22)
$chkSim.Anchor = 'Bottom,Left'
$form.Controls.Add($chkSim)

$chkClose = New-Object System.Windows.Forms.CheckBox
$chkClose.Text = 'Tutup otomatis aplikasi yang memblokir (Chrome, Edge, VS Code, Discord, Steam, Arduino). SIMPAN PEKERJAAN DULU!'
$chkClose.Checked = $false
$chkClose.Location = New-Object System.Drawing.Point(12, 660)
$chkClose.Size = New-Object System.Drawing.Size(860, 22)
$chkClose.Anchor = 'Bottom,Left'
$form.Controls.Add($chkClose)

$chkRecycle = New-Object System.Windows.Forms.CheckBox
$chkRecycle.Text = 'Item "PERIKSA DULU" dikirim ke Recycle Bin (bisa dikembalikan)'
$chkRecycle.Checked = $true
$chkRecycle.Location = New-Object System.Drawing.Point(12, 684)
$chkRecycle.Size = New-Object System.Drawing.Size(500, 22)
$chkRecycle.Anchor = 'Bottom,Left'
$form.Controls.Add($chkRecycle)

$btnDelete = New-Object System.Windows.Forms.Button
$btnDelete.Text = '2. HAPUS yang dicentang'
$btnDelete.Location = New-Object System.Drawing.Point(880, 596)
$btnDelete.Size = New-Object System.Drawing.Size(242, 40)
$btnDelete.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$btnDelete.BackColor = [System.Drawing.Color]::Firebrick
$btnDelete.ForeColor = [System.Drawing.Color]::White
$btnDelete.Anchor = 'Bottom,Right'
$btnDelete.Enabled = $false
$form.Controls.Add($btnDelete)

$lblStatus = New-Object System.Windows.Forms.Label
$lblStatus.UseMnemonic = $false
$lblStatus.Location = New-Object System.Drawing.Point(520, 686)
$lblStatus.Size = New-Object System.Drawing.Size(602, 22)
$lblStatus.Anchor = 'Bottom,Left,Right'
$lblStatus.Text = 'Klik Scan untuk memulai.'
$form.Controls.Add($lblStatus)

# ---------------------------------------------------------------------
#  Logika UI
# ---------------------------------------------------------------------
function Update-Free {
    $dl = $script:TargetDrive + ':'
    try {
        $di = New-Object System.IO.DriveInfo($script:TargetDrive + ':\')
        $lblFree.Text = ('Drive {0} kosong {1} dari {2}' -f $dl, (Format-Size $di.AvailableFreeSpace), (Format-Size $di.TotalSize))
    } catch { $lblFree.Text = 'Drive ' + $dl }
}

function Update-Total {
    if ($script:Busy) { return }
    $n = 0
    $sum = [int64]0
    foreach ($li in $lv.CheckedItems) {
        $n++
        $sum += [int64]$li.Tag.Size
    }
    $lblTotal.Text = ('Dipilih: {0} item (perkiraan {1})' -f $n, (Format-Size $sum))
    $btnDelete.Enabled = ($n -gt 0)
}

function Add-Row($it) {
    $li = New-Object System.Windows.Forms.ListViewItem($it.Name)
    $statusText = 'JANGAN DIHAPUS'
    if ($it.Status -eq 'SAFE') { $statusText = 'AMAN' }
    elseif ($it.Status -eq 'REVIEW') {
        if ($it.Hidden) { $statusText = 'TERSEMBUNYI' } else { $statusText = 'PERIKSA DULU' }
    }
    [void]$li.SubItems.Add($statusText)
    $sizeText = '-'
    if ($it.Size -gt 0) { $sizeText = Format-Size $it.Size }
    [void]$li.SubItems.Add($sizeText)
    [void]$li.SubItems.Add($it.Note)
    [void]$li.SubItems.Add($it.Path)
    $li.Tag = $it
    if ($it.Status -eq 'SAFE') {
        $li.ForeColor = [System.Drawing.Color]::DarkGreen
        $li.Group = $grpSafe
    } elseif ($it.Status -eq 'REVIEW') {
        if ($it.Hidden) {
            $li.ForeColor = [System.Drawing.Color]::DarkMagenta
            $li.Group = $grpHidden
        } else {
            $li.ForeColor = [System.Drawing.Color]::DarkOrange
            $li.Group = $grpReview
        }
    } else {
        $li.ForeColor = [System.Drawing.Color]::Firebrick
        $li.Group = $grpProt
    }
    [void]$lv.Items.Add($li)
    if ($it.Status -eq 'SAFE' -and $it.Mode -ne 'RecycleBin') { $li.Checked = $true }
}

function Invoke-Scan {
    $script:Busy = $true
    $btnScan.Enabled = $false
    $btnDelete.Enabled = $false
    $cboDrive.Enabled = $false
    $lv.BeginUpdate()
    $lv.Items.Clear()
    $safe = @(); $hiddenItems = @(); $review = @(); $prot = @()
    $drive = $script:TargetDrive
    $driveRoot = $drive + ':\'

    $defs = Get-SafeDefs $drive
    foreach ($d in $defs) {
        $lblStatus.Text = 'Memindai: ' + $d.Name
        Pump
        $existing = @($d.Paths | Where-Object { Test-Path -LiteralPath $_ -PathType Container })
        if ($existing.Count -eq 0) { continue }
        $sz = [int64]0
        foreach ($p in $existing) { $sz += (Get-DirSize $p) }
        if ($sz -lt 1MB) { continue }
        $note = $d.Note
        $run = @(Get-RunningProcs $d.Procs)
        if ($run.Count -gt 0) { $note = 'APLIKASI TERBUKA: ' + ($run -join ', ') + ' | ' + $note }
        $safe += New-Entry 'SAFE' $d.Name $d.Root $existing $d.Mode $sz $note $d.Procs
    }

    $min = [int64]$numMB.Value * 1MB
    $prefixes = @()
    foreach ($d in $defs) { foreach ($p in $d.Paths) { $prefixes += $p } }

    if ($chkLarge.Checked) {
        $userDrive = ([System.IO.Path]::GetPathRoot($UserHome)).Substring(0, 1)
        $isWindowsDrive = ($drive -ieq $env:SystemDrive.Substring(0, 1))
        if ($isWindowsDrive -and $userDrive -ieq $drive) {
            $scanRoot = $UserHome
            $prefixes += (Join-Path $UserHome 'OneDrive')
        } else {
            $scanRoot = $driveRoot
            foreach ($sysName in $script:SkipTop) { $prefixes += (Join-Path $scanRoot $sysName) }
        }
        $files = Find-LargeFiles $scanRoot $min $prefixes
        foreach ($f in $files) {
            $cls = Get-FileClass $f
            $e = New-Entry $cls[0] $f.Name $f.FullName @($f.FullName) 'File' $f.Length $cls[1]
            if ($cls[0] -eq 'PROTECTED') { $prot += $e } else { $review += $e }
        }
    }

    if ($chkHidden.Checked) {
        $hiddenPrefixes = @($prefixes)
        foreach ($sysName in $script:SkipTop) { $hiddenPrefixes += (Join-Path $driveRoot $sysName) }
        $hiddenFiles = Find-HiddenFiles $driveRoot $min $hiddenPrefixes
        foreach ($f in $hiddenFiles) {
            $cls = Get-HiddenClass $f
            $e = New-Entry $cls[0] $f.Name $f.FullName @($f.FullName) 'File' $f.Length $cls[1] @() $true
            if ($cls[0] -eq 'PROTECTED') { $prot += $e } else { $hiddenItems += $e }
        }
    }

    $prot += Get-ProtectedStatic $drive
    $prot = @($prot | Sort-Object Path -Unique)

    foreach ($e in ($safe | Sort-Object Size -Descending)) { Add-Row $e }
    foreach ($e in ($hiddenItems | Sort-Object Size -Descending)) { Add-Row $e }
    foreach ($e in ($review | Sort-Object Size -Descending)) { Add-Row $e }
    foreach ($e in ($prot | Sort-Object Size -Descending)) { Add-Row $e }
    $lv.EndUpdate()

    $safeSum = [int64]0
    foreach ($e in $safe) { $safeSum += $e.Size }
    $lblStatus.Text = ('Drive {0}: AMAN {1} item ({2}) | TERSEMBUNYI {3} | PERIKSA DULU {4} | TERLINDUNGI {5}' -f $drive, $safe.Count, (Format-Size $safeSum), $hiddenItems.Count, $review.Count, $prot.Count)
    $script:Busy = $false
    $btnScan.Enabled = $true
    $cboDrive.Enabled = $true
    Update-Free
    Update-Total
    Write-Log ('SCAN drive {0}: aman={1} ({2}), tersembunyi={3}, periksa={4}, terlindungi={5}' -f $drive, $safe.Count, (Format-Size $safeSum), $hiddenItems.Count, $review.Count, $prot.Count)
}

$lv.Add_ItemCheck({
    param($sender, $e)
    $item = $lv.Items[$e.Index]
    if ($item.Tag -and $item.Tag.Status -eq 'PROTECTED') { $e.NewValue = $e.CurrentValue }
})
$lv.Add_ItemChecked({ Update-Total })

$lv.Add_DoubleClick({
    if ($lv.SelectedItems.Count -gt 0) {
        $t = $lv.SelectedItems[0].Tag
        if (Test-Path -LiteralPath $t.Path -PathType Leaf) {
            Start-Process explorer.exe ('/select,"' + $t.Path + '"')
        } elseif (Test-Path -LiteralPath $t.Path -PathType Container) {
            Start-Process explorer.exe ('"' + $t.Path + '"')
        }
    }
})

$btnScan.Add_Click({ Invoke-Scan })

$btnAdmin.Add_Click({
    try {
        $psExe = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
        Start-Process -FilePath $psExe -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-File', $PSCommandPath) -Verb RunAs
        $form.Close()
    } catch {
        [System.Windows.Forms.MessageBox]::Show('Gagal meminta hak Administrator. Coba klik kanan shortcut > Run as administrator.', 'BersihDisk', 'OK', 'Warning') | Out-Null
    }
})

$cboDrive.Add_SelectedIndexChanged({
    if ($script:Busy) { return }
    $v = [string]$cboDrive.SelectedItem
    if ($v.Length -lt 1) { return }
    $script:TargetDrive = $v.Substring(0, 1)
    $btnBin.Text = 'Kosongkan Recycle Bin ' + ($script:TargetDrive + ':')
    $lv.Items.Clear()
    Update-Total
    Update-Free
    $lblStatus.Text = ('Drive {0} dipilih. Klik Scan untuk memindai.' -f ($script:TargetDrive + ':'))
})

$btnSelSafe.Add_Click({
    $script:Busy = $true
    foreach ($li in $lv.Items) { if ($li.Tag.Status -eq 'SAFE') { $li.Checked = $true } }
    $script:Busy = $false
    Update-Total
})

$btnClear.Add_Click({
    $script:Busy = $true
    foreach ($li in $lv.Items) { $li.Checked = $false }
    $script:Busy = $false
    Update-Total
})

$btnBin.Add_Click({
    $dl = $script:TargetDrive
    $r = [System.Windows.Forms.MessageBox]::Show(('Kosongkan Recycle Bin drive {0}:? Isinya tidak bisa dikembalikan lagi.' -f $dl), 'Konfirmasi', 'YesNo', 'Warning')
    if ($r -eq 'Yes') {
        try {
            Clear-RecycleBin -DriveLetter ([char]$dl) -Force -ErrorAction Stop
            $lblStatus.Text = ('Recycle Bin drive {0}: dikosongkan.' -f $dl)
            Write-Log ('Recycle Bin drive {0}: dikosongkan' -f $dl)
        }
        catch { $lblStatus.Text = ('Recycle Bin drive {0}: sudah kosong atau gagal dikosongkan.' -f $dl) }
        Update-Free
    }
})

$btnDelete.Add_Click({
    $sel = @()
    foreach ($li in $lv.CheckedItems) {
        if ($li.Tag.Status -ne 'PROTECTED') { $sel += $li.Tag }
    }
    if ($sel.Count -eq 0) { return }

    $simulate = $chkSim.Checked
    $recycle = $chkRecycle.Checked
    $autoClose = $chkClose.Checked
    $sum = [int64]0
    foreach ($s in $sel) { $sum += $s.Size }
    $reviewSel = @($sel | Where-Object { $_.Status -eq 'REVIEW' -and -not $_.Hidden })
    $hiddenSel = @($sel | Where-Object { $_.Status -eq 'REVIEW' -and $_.Hidden })
    $binSel = @($sel | Where-Object { $_.Mode -eq 'RecycleBin' })
    if ($binSel.Count -gt 0) { $sel = @($binSel) + @($sel | Where-Object { $_.Mode -ne 'RecycleBin' }) }
    $blockers = @(Get-Blockers $sel)

    $mode = 'SIMULASI (tidak ada yang dihapus)'
    if (-not $simulate) { $mode = 'HAPUS SUNGGUHAN' }
    $msg = ('Drive: {0}' + "`n" + 'Item dipilih: {1}' + "`n" + 'Perkiraan ruang: {2}' + "`n" + 'Mode: {3}') -f ($script:TargetDrive + ':'), $sel.Count, (Format-Size $sum), $mode
    if ((-not $simulate) -and $binSel.Count -gt 0) {
        $msg += "`n`n" + ('Recycle Bin drive {0}: akan DIKOSONGKAN PERMANEN.' -f $script:TargetDrive)
    }
    if ((-not $simulate) -and $blockers.Count -gt 0) {
        if ($autoClose) {
            $msg += "`n`n" + 'Aplikasi ini akan DITUTUP paksa: ' + ($blockers -join ', ') + "`n" + '(data yang belum disimpan bisa hilang)'
        } else {
            $msg += "`n`n" + 'Aplikasi ini masih terbuka dan item terkait akan DILEWATI: ' + ($blockers -join ', ')
        }
    }
    if ((-not $simulate) -and ($reviewSel.Count -gt 0 -or $hiddenSel.Count -gt 0)) {
        if ($reviewSel.Count -gt 0) { $msg += "`n`n" + ('PERHATIAN: {0} item "PERIKSA DULU" ikut dipilih.' -f $reviewSel.Count) }
        if ($hiddenSel.Count -gt 0) { $msg += "`n`n" + ('PERHATIAN: {0} FILE TERSEMBUNYI ikut dipilih.' -f $hiddenSel.Count) }
        if ($recycle) { $msg += "`n" + 'Item ini dikirim ke Recycle Bin (ruang baru kosong setelah Recycle Bin dikosongkan).' }
        else { $msg += "`n" + 'Item ini akan DIHAPUS PERMANEN.' }
    }
    $msg += "`n`nLanjutkan?"
    $icon = 'Question'
    if (-not $simulate) { $icon = 'Warning' }
    $ans = [System.Windows.Forms.MessageBox]::Show($msg, 'Konfirmasi', 'YesNo', $icon)
    if ($ans -ne 'Yes') { return }

    $script:Busy = $true
    $btnDelete.Enabled = $false
    $btnScan.Enabled = $false
    $cboDrive.Enabled = $false
    Write-Log ('=== MULAI drive {0} ({1}) ===' -f $script:TargetDrive, $mode)

    $notes = @()
    if ((-not $simulate) -and $autoClose -and $blockers.Count -gt 0) {
        $lblStatus.Text = 'Menutup aplikasi: ' + ($blockers -join ', ')
        Pump
        $cr = Stop-BlockingApps $blockers
        if ($cr.Closed.Count -gt 0) { $notes += 'Aplikasi ditutup: ' + ($cr.Closed -join ', ') }
        if ($cr.Kept.Count -gt 0) { $notes += 'TIDAK ditutup (menjalankan program ini): ' + ($cr.Kept -join ', ') }
        Write-Log ('Tutup aplikasi: {0}' -f ($cr.Closed -join ', '))
    }

    $freedTotal = [int64]0
    $failed = 0
    $skippedApps = @()
    $report = @()
    $i = 0
    foreach ($it in $sel) {
        $i++
        $lblStatus.Text = ('({0}/{1}) {2}' -f $i, $sel.Count, $it.Name)
        Pump
        $r = Remove-Target $it $simulate $recycle
        $freedTotal += $r.Freed
        $failed += $r.Failed
        if ($r.Blockers.Count -gt 0) { $skippedApps += $r.Blockers }
        $report += [pscustomobject]@{ Name = $it.Name; Freed = $r.Freed; Text = ('{0}: {1} [{2}]' -f $it.Name, (Format-Size $r.Freed), $r.Msg) }
        Write-Log ('{0} | {1} | {2}' -f $it.Path, (Format-Size $r.Freed), $r.Msg)
        foreach ($fs in $r.FailedSample) { Write-Log ('   gagal: ' + $fs) }
    }
    Write-Log ('=== SELESAI: {0} ===' -f (Format-Size $freedTotal))
    $script:Busy = $false
    $btnScan.Enabled = $true
    $cboDrive.Enabled = $true
    Update-Free

    $head = 'Ruang yang dibebaskan: ' + (Format-Size $freedTotal)
    if ($simulate) { $head = 'SIMULASI selesai. Perkiraan yang bisa dibebaskan: ' + (Format-Size $freedTotal) + "`n(Tidak ada yang dihapus. Hapus centang MODE SIMULASI untuk menghapus.)" }
    $skippedApps = @($skippedApps | Select-Object -Unique)
    if ($skippedApps.Count -gt 0) {
        $notes += 'Dilewati karena aplikasi masih terbuka: ' + ($skippedApps -join ', ') + '. Tutup aplikasinya lalu Scan ulang, atau centang "Tutup otomatis".'
    }
    if ($failed -gt 0) {
        $notes += ('{0} file/folder sedang dipakai sistem atau aplikasi lain, dilewati (normal untuk folder Temp).' -f $failed)
    }
    $lines = ($report | Sort-Object Freed -Descending | Select-Object -First 20 | ForEach-Object { $_.Text }) -join "`n"
    $text = $head
    if ($notes.Count -gt 0) { $text += "`n`n" + ($notes -join "`n") }
    $text += "`n`n" + $lines + "`n`nLog: " + $LogFile
    [System.Windows.Forms.MessageBox]::Show($text, 'Hasil', 'OK', 'Information') | Out-Null
    $lblStatus.Text = 'Selesai. Klik Scan lagi untuk memperbarui daftar.'
    if (-not $simulate) { Invoke-Scan }
})

$form.Add_Shown({ Update-Free })
[void]$form.ShowDialog()
