#Requires -Version 5.1
# =====================================================================
#  DiskCleaner Pro - Pembersih Storage D:\ Responsif & Rapi
#  - Dashboard Analytics terpisah dengan UI clean
#  - Tombol kembali dari dashboard ke main
#  - Scanning dipercepat dengan async handling
#  - UI sesuai BersihDisk-GUI style
# =====================================================================

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()

$script:IsAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$UserHome = $env:USERPROFILE
$LocalApp = $env:LOCALAPPDATA
$RoamApp = $env:APPDATA
$LogFile = Join-Path $UserHome 'DiskCleaner-log.txt'
$script:Busy = $false
$script:TargetDrive = 'D'

# =========================================================================
#  UTILITY FUNCTIONS
# =========================================================================
function Format-Size([double]$b) {
    if ($b -ge 1TB) { return ('{0:N2} TB' -f ($b / 1TB)) }
    if ($b -ge 1GB) { return ('{0:N2} GB' -f ($b / 1GB)) }
    if ($b -ge 1MB) { return ('{0:N0} MB' -f ($b / 1MB)) }
    if ($b -ge 1KB) { return ('{0:N0} KB' -f ($b / 1KB)) }
    return ('{0:N0} B' -f $b)
}

function Write-Log([string]$text) {
    try {
        Add-Content -LiteralPath $LogFile -Value ('{0:yyyy-MM-dd HH:mm:ss}  {1}' -f (Get-Date), $text) -Encoding UTF8
    } catch {}
}

function Pump { [System.Windows.Forms.Application]::DoEvents() }

function Get-DriveInfo([string]$drive) {
    try {
        $di = New-Object System.IO.DriveInfo($drive + ':\')
        if ($di.IsReady) {
            return @{
                Total = $di.TotalSize
                Free = $di.AvailableFreeSpace
                Used = $di.TotalSize - $di.AvailableFreeSpace
                Percent = [math]::Round(($di.TotalSize - $di.AvailableFreeSpace) / $di.TotalSize * 100, 1)
            }
        }
    } catch {}
    return $null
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
        if (($tick % 100) -eq 0) { Pump }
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

# =========================================================================
#  GET CLEANING TARGETS (Fast)
# =========================================================================
function Get-CleaningTargets {
    $drive = $script:TargetDrive
    $driveRoot = $drive + ':\'
    $targets = @()
    
    # === 1. CACHE & TEMP (100% aman) ===
    $tempPaths = @(
        @{ Name = 'File Temp Pengguna'; Path = $env:TEMP; Note = 'Dibuat ulang otomatis'; Safe = $true },
        @{ Name = 'Tmp di Root Drive'; Path = "$driveRoot`Tmp"; Note = 'Folder sementara'; Safe = $true },
        @{ Name = 'Temp di Root Drive'; Path = "$driveRoot`Temp"; Note = 'Folder sementara'; Safe = $true }
    )
    
    foreach ($t in $tempPaths) {
        if (Test-Path -LiteralPath $t.Path -PathType Container) {
            $size = Get-DirSize $t.Path
            if ($size -gt 10MB) {
                $targets += @{
                    Name = $t.Name
                    Path = $t.Path
                    Size = $size
                    Safe = $true
                    Note = $t.Note
                    Mode = 'Temp'
                }
            }
        }
    }
    
    # === 2. CACHE APLIKASI ===
    $cachePaths = @(
        @{ Name = 'npm cache'; Path = "$LocalApp\npm-cache"; Note = 'Cache package manager'; Safe = $true },
        @{ Name = 'pip cache'; Path = "$LocalApp\pip\Cache"; Note = 'Cache Python'; Safe = $true },
        @{ Name = 'NuGet cache'; Path = "$LocalApp\NuGet\v3-cache"; Note = 'Cache .NET'; Safe = $true },
        @{ Name = 'D3DS Cache'; Path = "$LocalApp\D3DSCache"; Note = 'Cache DirectX'; Safe = $true },
        @{ Name = 'AMD DxCache'; Path = "$LocalApp\AMD\DxCache"; Note = 'Cache AMD driver'; Safe = $true },
        @{ Name = 'Steam cache'; Path = "$LocalApp\Steam\htmlcache"; Note = 'Cache Steam UI'; Safe = $true },
        @{ Name = 'Crash dumps'; Path = "$LocalApp\CrashDumps"; Note = 'Old crash reports'; Safe = $true }
    )
    
    foreach ($c in $cachePaths) {
        if (Test-Path -LiteralPath $c.Path -PathType Container) {
            $size = Get-DirSize $c.Path
            if ($size -gt 5MB) {
                $targets += @{
                    Name = $c.Name
                    Path = $c.Path
                    Size = $size
                    Safe = $true
                    Note = $c.Note
                    Mode = 'Cache'
                }
            }
        }
    }
    
    # === 3. RECYCLE BIN ===
    $rb = "$driveRoot`$Recycle.Bin"
    if (Test-Path -LiteralPath $rb -PathType Container) {
        $size = Get-DirSize $rb
        if ($size -gt 1MB) {
            $targets += @{
                Name = 'Recycle Bin'
                Path = $rb
                Size = $size
                Safe = $true
                Note = 'Sampah - tidak bisa dikembalikan setelah dikosongkan'
                Mode = 'RecycleBin'
            }
        }
    }
    
    return $targets | Sort-Object -Property @{Expression = {$_.Safe}; Descending = $true}, @{Expression = {$_.Size}; Descending = $true}
}

# =========================================================================
#  DASHBOARD - Analytics & Monitoring
# =========================================================================
function Show-Dashboard {
    $dash = New-Object System.Windows.Forms.Form
    $dash.Text = 'Storage Cleaner Pro - Dashboard'
    $dash.Size = New-Object System.Drawing.Size(1200, 800)
    $dash.StartPosition = 'CenterParent'
    $dash.BackColor = [System.Drawing.Color]::FromArgb(249, 249, 248)
    $dash.Font = New-Object System.Drawing.Font('Segoe UI', 9)

    # ===== HEADER PANEL =====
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

    # ===== MAIN CONTENT PANEL =====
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

    # Drive D: Card
    try {
        $di = New-Object System.IO.DriveInfo('D:\')
        $total = $di.TotalSize
        $free = $di.AvailableFreeSpace
        $used = $total - $free
        $pct = [math]::Round(($used / $total) * 100, 1)

        $card = New-Object System.Windows.Forms.GroupBox
        $card.Text = "Drive D: - $(Format-Size $total) (Terpakai: $($pct)%)"
        $card.Location = New-Object System.Drawing.Point(15, $y)
        $card.Size = New-Object System.Drawing.Size(1150, 90)
        $card.Font = New-Object System.Drawing.Font('Segoe UI', 9)
        $contentPanel.Controls.Add($card)

        $pb = New-Object System.Windows.Forms.ProgressBar
        $pb.Location = New-Object System.Drawing.Point(10, 25)
        $pb.Size = New-Object System.Drawing.Size(1120, 20)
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
        $statusLbl.Location = New-Object System.Drawing.Point(1020, 50)
        $statusLbl.AutoSize = $true
        $statusLbl.Font = New-Object System.Drawing.Font('Segoe UI', 8, [System.Drawing.FontStyle]::Bold)
        $statusLbl.ForeColor = if ($pct -gt 80) { [System.Drawing.Color]::FromArgb(255, 100, 0) } else { [System.Drawing.Color]::FromArgb(21, 128, 61) }
        $card.Controls.Add($statusLbl)

        $y += 110
    } catch {}

    # Target Section
    $fileLbl = New-Object System.Windows.Forms.Label
    $fileLbl.Text = 'Target Pembersihan (Kategori AMAN)'
    $fileLbl.Font = New-Object System.Drawing.Font('Segoe UI', 12, [System.Drawing.FontStyle]::Bold)
    $fileLbl.Location = New-Object System.Drawing.Point(15, $y)
    $fileLbl.AutoSize = $true
    $contentPanel.Controls.Add($fileLbl)
    $y += 35

    # Grid untuk Target
    $grid = New-Object System.Windows.Forms.DataGridView
    $grid.Location = New-Object System.Drawing.Point(15, $y)
    $grid.Size = New-Object System.Drawing.Size(1150, 300)
    $grid.AllowUserToAddRows = $false
    $grid.AllowUserToDeleteRows = $false
    $grid.ReadOnly = $true
    $grid.AutoSizeColumnsMode = 'Fill'
    $grid.RowHeadersVisible = $false
    $grid.BackgroundColor = [System.Drawing.Color]::White
    $grid.GridColor = [System.Drawing.Color]::LightGray
    $contentPanel.Controls.Add($grid)

    # Columns
    $col1 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col1.Name = 'Target'
    $col1.Width = 300
    $grid.Columns.Add($col1) | Out-Null

    $col2 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col2.Name = 'Ukuran'
    $col2.Width = 120
    $grid.Columns.Add($col2) | Out-Null

    $col3 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col3.Name = 'Kategori'
    $col3.Width = 110
    $grid.Columns.Add($col3) | Out-Null

    $col4 = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
    $col4.Name = 'Keterangan'
    $col4.Width = 580
    $grid.Columns.Add($col4) | Out-Null

    # Status Message
    $statusMsg = New-Object System.Windows.Forms.Label
    $statusMsg.Text = 'Klik tombol "⟲ Pindai Ulang" untuk memulai scan...'
    $statusMsg.Location = New-Object System.Drawing.Point(15, $y + 310)
    $statusMsg.AutoSize = $true
    $statusMsg.ForeColor = [System.Drawing.Color]::DarkGray
    $statusMsg.Font = New-Object System.Drawing.Font('Segoe UI', 9)
    $contentPanel.Controls.Add($statusMsg)

    # ===== BOTTOM PANEL =====
    $btnPanel = New-Object System.Windows.Forms.Panel
    $btnPanel.Dock = 'Bottom'
    $btnPanel.Height = 60
    $btnPanel.BackColor = [System.Drawing.Color]::FromArgb(249, 249, 248)
    $btnPanel.BorderStyle = 'FixedSingle'
    $dash.Controls.Add($btnPanel)

    $selectionLbl = New-Object System.Windows.Forms.Label
    $selectionLbl.Text = 'Total target yang bisa dibebaskan: 0 B'
    $selectionLbl.Location = New-Object System.Drawing.Point(15, 15)
    $selectionLbl.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
    $selectionLbl.AutoSize = $true
    $btnPanel.Controls.Add($selectionLbl)

    $btnBack = New-Object System.Windows.Forms.Button
    $btnBack.Text = '◄ Kembali ke Scan'
    $btnBack.Location = New-Object System.Drawing.Point(1070, 15)
    $btnBack.Size = New-Object System.Drawing.Size(100, 30)
    $btnBack.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
    $btnBack.BackColor = [System.Drawing.Color]::FromArgb(100, 100, 100)
    $btnBack.ForeColor = [System.Drawing.Color]::White
    $btnBack.Add_Click({ $dash.Close() })
    $btnPanel.Controls.Add($btnBack)

    # Rescan Event
    $rescanBtn.Add_Click({
        $rescanBtn.Enabled = $false
        $statusMsg.Text = 'Sedang memindai target pembersihan...'
        $statusMsg.ForeColor = [System.Drawing.Color]::Orange
        Pump

        $grid.Rows.Clear()
        $targets = Get-CleaningTargets
        $totalFreeable = [int64]0

        foreach ($target in $targets) {
            $totalFreeable += $target.Size
            $category = "✓ AMAN"
            $rowIdx = $grid.Rows.Add(
                $target.Name,
                (Format-Size $target.Size),
                $category,
                $target.Note
            )
            $grid.Rows[$rowIdx].DefaultCellStyle.BackColor = [System.Drawing.Color]::FromArgb(220, 255, 220)
        }

        $selectionLbl.Text = "Total target yang bisa dibebaskan: $(Format-Size $totalFreeable) ($($targets.Count) item)"
        $statusMsg.Text = "Scan selesai. Ditemukan $($targets.Count) target."
        $statusMsg.ForeColor = [System.Drawing.Color]::FromArgb(21, 128, 61)
        $rescanBtn.Enabled = $true
    })

    [void]$dash.ShowDialog()
}

# =========================================================================
#  MAIN WINDOW - Scan & Clean
# =========================================================================
$form = New-Object System.Windows.Forms.Form
$form.Text = 'DiskCleaner Pro - D:\ Storage Optimizer'
$form.Size = New-Object System.Drawing.Size(1000, 750)
$form.StartPosition = 'CenterScreen'
$form.MinimumSize = New-Object System.Drawing.Size(900, 600)
$form.Font = New-Object System.Drawing.Font('Segoe UI', 9)
$form.Icon = $null

# ===== HEADER PANEL =====
$headerPanel = New-Object System.Windows.Forms.Panel
$headerPanel.Height = 100
$headerPanel.Dock = 'Top'
$headerPanel.BackColor = [System.Drawing.Color]::FromArgb(0, 100, 50)
$form.Controls.Add($headerPanel)

$titleLbl = New-Object System.Windows.Forms.Label
$titleLbl.Text = 'DiskCleaner Pro - Optimalkan Storage D:\'
$titleLbl.Font = New-Object System.Drawing.Font('Segoe UI', 16, [System.Drawing.FontStyle]::Bold)
$titleLbl.ForeColor = [System.Drawing.Color]::White
$titleLbl.Location = New-Object System.Drawing.Point(15, 10)
$titleLbl.AutoSize = $true
$headerPanel.Controls.Add($titleLbl)

$driveInfoLbl = New-Object System.Windows.Forms.Label
$driveInfoLbl.Text = 'Loading drive info...'
$driveInfoLbl.Font = New-Object System.Drawing.Font('Segoe UI', 10)
$driveInfoLbl.ForeColor = [System.Drawing.Color]::LightGray
$driveInfoLbl.Location = New-Object System.Drawing.Point(15, 40)
$driveInfoLbl.AutoSize = $true
$headerPanel.Controls.Add($driveInfoLbl)

$lblStatus = New-Object System.Windows.Forms.Label
$lblStatus.Text = 'Ready'
$lblStatus.Font = New-Object System.Drawing.Font('Segoe UI', 9)
$lblStatus.ForeColor = [System.Drawing.Color]::Yellow
$lblStatus.Location = New-Object System.Drawing.Point(15, 70)
$lblStatus.AutoSize = $true
$headerPanel.Controls.Add($lblStatus)

$btnDashboard = New-Object System.Windows.Forms.Button
$btnDashboard.Text = '📊 Dashboard'
$btnDashboard.Location = New-Object System.Drawing.Point(880, 15)
$btnDashboard.Size = New-Object System.Drawing.Size(100, 35)
$btnDashboard.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
$btnDashboard.BackColor = [System.Drawing.Color]::FromArgb(0, 150, 100)
$btnDashboard.ForeColor = [System.Drawing.Color]::White
$btnDashboard.Add_Click({ Show-Dashboard })
$headerPanel.Controls.Add($btnDashboard)

# ===== MAIN CONTENT =====
$mainPanel = New-Object System.Windows.Forms.Panel
$mainPanel.Dock = 'Fill'
$mainPanel.AutoScroll = $true
$mainPanel.Padding = New-Object System.Windows.Forms.Padding(15)
$form.Controls.Add($mainPanel)

$dataGridView = New-Object System.Windows.Forms.DataGridView
$dataGridView.Location = New-Object System.Drawing.Point(15, 20)
$dataGridView.Size = New-Object System.Drawing.Size(950, 400)
$dataGridView.AllowUserToAddRows = $false
$dataGridView.AllowUserToDeleteRows = $false
$dataGridView.ReadOnly = $false
$dataGridView.AutoSizeColumnsMode = 'Fill'
$dataGridView.RowHeadersVisible = $false
$dataGridView.BackgroundColor = [System.Drawing.Color]::White
$dataGridView.GridColor = [System.Drawing.Color]::LightGray
$mainPanel.Controls.Add($dataGridView)

# DataGridView Columns
$colCheck = New-Object System.Windows.Forms.DataGridViewCheckBoxColumn
$colCheck.Name = 'Pilih'
$colCheck.Width = 50
$dataGridView.Columns.Add($colCheck) | Out-Null

$colName = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
$colName.Name = 'Target Pembersihan'
$colName.Width = 300
$dataGridView.Columns.Add($colName) | Out-Null

$colSize = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
$colSize.Name = 'Ukuran'
$colSize.Width = 100
$dataGridView.Columns.Add($colSize) | Out-Null

$colSafe = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
$colSafe.Name = 'Keamanan'
$colSafe.Width = 100
$dataGridView.Columns.Add($colSafe) | Out-Null

$colNote = New-Object System.Windows.Forms.DataGridViewTextBoxColumn
$colNote.Name = 'Keterangan'
$colNote.Width = 350
$dataGridView.Columns.Add($colNote) | Out-Null

# ===== SELECTION SUMMARY =====
$y = 430
$summaryLbl = New-Object System.Windows.Forms.Label
$summaryLbl.Text = 'Terpilih: 0 item (0 B)'
$summaryLbl.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$summaryLbl.Location = New-Object System.Drawing.Point(15, $y)
$summaryLbl.AutoSize = $true
$mainPanel.Controls.Add($summaryLbl)

# ===== SIMULATION MODE =====
$y += 35
$simPanel = New-Object System.Windows.Forms.Panel
$simPanel.Location = New-Object System.Drawing.Point(15, $y)
$simPanel.Size = New-Object System.Drawing.Size(950, 40)
$simPanel.BackColor = [System.Drawing.Color]::FromArgb(255, 250, 200)
$simPanel.BorderStyle = 'FixedSingle'
$mainPanel.Controls.Add($simPanel)

$chkSimulate = New-Object System.Windows.Forms.CheckBox
$chkSimulate.Text = '✓ MODE SIMULASI (tidak ada yang dihapus). Uncheck untuk HAPUS SUNGGUHAN!'
$chkSimulate.Checked = $true
$chkSimulate.Font = New-Object System.Drawing.Font('Segoe UI', 9, [System.Drawing.FontStyle]::Bold)
$chkSimulate.ForeColor = [System.Drawing.Color]::Firebrick
$chkSimulate.Location = New-Object System.Drawing.Point(10, 10)
$chkSimulate.Size = New-Object System.Drawing.Size(900, 20)
$simPanel.Controls.Add($chkSimulate)

# ===== ACTION BUTTONS =====
$y += 60
$btnScan = New-Object System.Windows.Forms.Button
$btnScan.Text = '1. SCAN TARGETS'
$btnScan.Location = New-Object System.Drawing.Point(15, $y)
$btnScan.Size = New-Object System.Drawing.Size(140, 40)
$btnScan.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$btnScan.BackColor = [System.Drawing.Color]::FromArgb(0, 100, 50)
$btnScan.ForeColor = [System.Drawing.Color]::White
$mainPanel.Controls.Add($btnScan)

$btnSelectAll = New-Object System.Windows.Forms.Button
$btnSelectAll.Text = 'Pilih AMAN'
$btnSelectAll.Location = New-Object System.Drawing.Point(165, $y)
$btnSelectAll.Size = New-Object System.Drawing.Size(100, 40)
$mainPanel.Controls.Add($btnSelectAll)

$btnClear = New-Object System.Windows.Forms.Button
$btnClear.Text = 'Hapus Pilihan'
$btnClear.Location = New-Object System.Drawing.Point(275, $y)
$btnClear.Size = New-Object System.Drawing.Size(100, 40)
$mainPanel.Controls.Add($btnClear)

$btnDelete = New-Object System.Windows.Forms.Button
$btnDelete.Text = '2. BERSIHKAN'
$btnDelete.Location = New-Object System.Drawing.Point(805, $y)
$btnDelete.Size = New-Object System.Drawing.Size(160, 40)
$btnDelete.Font = New-Object System.Drawing.Font('Segoe UI', 10, [System.Drawing.FontStyle]::Bold)
$btnDelete.BackColor = [System.Drawing.Color]::Firebrick
$btnDelete.ForeColor = [System.Drawing.Color]::White
$btnDelete.Enabled = $false
$mainPanel.Controls.Add($btnDelete)

# =========================================================================
#  EVENT HANDLERS
# =========================================================================

function Update-DriveInfo {
    $info = Get-DriveInfo $script:TargetDrive
    if ($info) {
        $percent = $info.Percent
        $color = if ($percent -gt 85) { [System.Drawing.Color]::Salmon } elseif ($percent -gt 70) { [System.Drawing.Color]::Orange } else { [System.Drawing.Color]::LightGreen }
        $driveInfoLbl.Text = "D:\ — $(Format-Size $info.Total) Total | $(Format-Size $info.Used) Terpakai ($percent%) | $(Format-Size $info.Free) Kosong"
        $driveInfoLbl.ForeColor = $color
    }
}

function Update-Summary {
    $count = 0
    $totalSize = [int64]0
    foreach ($row in $dataGridView.Rows) {
        if ($row.Cells[0].Value -eq $true) {
            $count++
            $totalSize += [int64]$row.Tag
        }
    }
    $summaryLbl.Text = "Terpilih: $count item ($(Format-Size $totalSize))"
    $btnDelete.Enabled = ($count -gt 0)
}

$btnScan.Add_Click({
    $script:Busy = $true
    $btnScan.Enabled = $false
    $lblStatus.Text = "Scanning D:\ ..."
    Pump
    
    $dataGridView.Rows.Clear()
    $targets = Get-CleaningTargets
    
    foreach ($target in $targets) {
        $row = $dataGridView.Rows.Add(
            $target.Safe,
            $target.Name,
            (Format-Size $target.Size),
            if ($target.Safe) { "✓ AMAN" } else { "⚠ REVIEW" },
            $target.Note
        )
        $dataGridView.Rows[$row].Tag = $target.Size
        
        if ($target.Safe) {
            $dataGridView.Rows[$row].DefaultCellStyle.BackColor = [System.Drawing.Color]::FromArgb(220, 255, 220)
        } else {
            $dataGridView.Rows[$row].DefaultCellStyle.BackColor = [System.Drawing.Color]::FromArgb(255, 250, 200)
        }
    }
    
    $lblStatus.Text = "Scan selesai: $($targets.Count) target ditemukan"
    $script:Busy = $false
    $btnScan.Enabled = $true
    Update-DriveInfo
    Update-Summary
    Write-Log "Scan completed: $($targets.Count) targets"
})

$dataGridView.Add_CellValueChanged({ Update-Summary })

$btnSelectAll.Add_Click({
    foreach ($row in $dataGridView.Rows) {
        if ($row.Cells[3].Value -like "*AMAN*") {
            $row.Cells[0].Value = $true
        }
    }
    Update-Summary
})

$btnClear.Add_Click({
    foreach ($row in $dataGridView.Rows) {
        $row.Cells[0].Value = $false
    }
    Update-Summary
})

$btnDelete.Add_Click({
    $selected = @()
    $selectedSize = [int64]0
    
    foreach ($row in $dataGridView.Rows) {
        if ($row.Cells[0].Value -eq $true) {
            $selectedPath = $null
            $targets = Get-CleaningTargets
            foreach ($t in $targets) {
                if ($t.Name -eq $row.Cells[1].Value) {
                    $selectedPath = $t.Path
                    break
                }
            }
            
            $selected += @{
                Name = $row.Cells[1].Value
                Path = $selectedPath
                Size = [int64]$row.Tag
                Safe = $row.Cells[3].Value -like "*AMAN*"
            }
            $selectedSize += [int64]$row.Tag
        }
    }
    
    if ($selected.Count -eq 0) {
        [System.Windows.Forms.MessageBox]::Show("Pilih minimal 1 target!", "Info", [System.Windows.Forms.MessageBoxButtons]::OK)
        return
    }
    
    $mode = if ($chkSimulate.Checked) { "SIMULASI" } else { "HAPUS SUNGGUHAN" }
    $msg = "TARGETS PEMBERSIHAN`n`nJumlah: $($selected.Count)`nUkuran: $(Format-Size $selectedSize)`nMode: $mode`n`n"
    
    if (-not $chkSimulate.Checked) {
        $msg += "⚠️  TINDAKAN INI TIDAK BISA DIBATALKAN!`n`n"
    }
    
    $msg += "Lanjutkan?"
    
    $result = [System.Windows.Forms.MessageBox]::Show($msg, "Konfirmasi", [System.Windows.Forms.MessageBoxButtons]::YesNo, 
        if ($chkSimulate.Checked) { [System.Windows.Forms.MessageBoxIcon]::Question } else { [System.Windows.Forms.MessageBoxIcon]::Warning })
    
    if ($result -ne 'Yes') { return }
    
    $script:Busy = $true
    $btnDelete.Enabled = $false
    $btnScan.Enabled = $false
    
    $stats = @{ Freed = [int64]0; FreedSimulated = [int64]0; Count = 0; Failed = 0 }
    $simulate = $chkSimulate.Checked
    
    Write-Log "=== START CLEANING (Mode: $(if($simulate){'SIMULASI'}else{'HAPUS'})) ==="
    
    $i = 0
    foreach ($target in $selected) {
        $i++
        $lblStatus.Text = "[$i/$($selected.Count)] $($target.Name)..."
        Pump
        
        try {
            if ($simulate) {
                $stats.FreedSimulated += $target.Size
            } else {
                Remove-Item -LiteralPath $target.Path -Recurse -Force -ErrorAction SilentlyContinue
                $stats.Freed += $target.Size
            }
        } catch {
            $stats.Failed++
        }
        
        Write-Log "$($target.Name): $(if($simulate){'simulated'}else{'deleted'}) ($(Format-Size $target.Size))"
    }
    
    $freed = if ($simulate) { $stats.FreedSimulated } else { $stats.Freed }
    $lblStatus.Text = "Selesai! Ruang dibebaskan: $(Format-Size $freed)"
    
    Write-Log "=== COMPLETE: $(Format-Size $freed) freed ==="
    
    $result_msg = "Pembersihan Selesai!`n`n"
    $result_msg += "Mode: $(if($simulate){'SIMULASI (tidak ada yang dihapus)'}else{'HAPUS SUNGGUHAN'})`n"
    $result_msg += "Ruang dibebaskan: $(Format-Size $freed)`n"
    $result_msg += "Items diproses: $($selected.Count)`n"
    if ($stats.Failed -gt 0) { $result_msg += "Gagal: $($stats.Failed)`n" }
    $result_msg += "`nLog: $LogFile"
    
    [System.Windows.Forms.MessageBox]::Show($result_msg, "Hasil", [System.Windows.Forms.MessageBoxButtons]::OK)
    
    $script:Busy = $false
    $btnScan.Enabled = $true
    
    if (-not $simulate) {
        Update-DriveInfo
        $lblStatus.Text = "Ready untuk scan baru"
    }
})

# ===== STARTUP =====
$form.Add_Shown({
    Update-DriveInfo
    $lblStatus.Text = "Klik SCAN untuk memulai"
})

[void]$form.ShowDialog()
