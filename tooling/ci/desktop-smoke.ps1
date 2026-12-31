# Starts the built app on Windows, has it still running 20 seconds later
# and pictures the screen (tooling/ci/desktop-os.sh).
param([Parameter(Mandatory)][string]$Exe, [Parameter(Mandatory)][string]$Shot)
$ErrorActionPreference = 'Stop'

$log = "$Shot.log"
$app = Start-Process -FilePath (Resolve-Path $Exe) -PassThru -RedirectStandardError $log
Start-Sleep -Seconds 20
if ($app.HasExited) {
	Get-Content $log -Tail 40
	Write-Error "desktop-os: the app ended with code $($app.ExitCode) within 20 seconds"
	exit 1
}

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$bounds = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$image = New-Object System.Drawing.Bitmap $bounds.Width, $bounds.Height
[System.Drawing.Graphics]::FromImage($image).CopyFromScreen($bounds.Location, [System.Drawing.Point]::Empty, $bounds.Size)
$image.Save([System.IO.Path]::GetFullPath((Join-Path (Get-Location) $Shot)))
Stop-Process -Id $app.Id -Force
Write-Output "desktop-os: the app ran for 20 seconds, pictured at garam-desktop/$Shot"
