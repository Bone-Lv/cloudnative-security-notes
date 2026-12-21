<#
.SYNOPSIS
    把 Markdown 里的绝对图片路径批量改成相对路径。

.DESCRIPTION
    扫描指定目录下所有 .md,识别图片引用并分类:
      ![alt](file:///D:/x/a.png)   -> 绝对(file 协议)  可修
      ![alt](D:/x/a.png)           -> 绝对(盘符)       可修
      ![alt](D:\x\a.png)           -> 绝对(反斜杠)     可修
      ![alt](assets/a.png)         -> 已是相对         跳过
      ![alt](https://...)          -> 网络图           跳过
      ![alt](data:image/...)       -> Base64 内嵌      跳过

    默认只打印报表,不会改任何文件。加 -Apply 才真正写入。

.PARAMETER Root
    要扫描的目录,会递归。

.PARAMETER Apply
    真正把修改写回文件。不加则只诊断。

.EXAMPLE
    # 第一步:只看有什么问题,不改文件
    .\图片路径转相对.ps1 -Root "D:\你的笔记目录"

.EXAMPLE
    # 第二步:确认报表没问题后,真正写回
    .\图片路径转相对.ps1 -Root "D:\你的笔记目录" -Apply

.NOTES
    兼容 Windows PowerShell 5.1。改之前请自己备份或确认目录在 git 里。
    写回时保持 UTF-8 无 BOM。
#>
param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$Root,

    [switch]$Apply
)

$ErrorActionPreference = 'Stop'

try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch { }

function Get-RelPath {
    <#
      用 System.Uri 算相对路径(兼容 .NET Framework / PS 5.1)。
      跨盘符时返回 $null。
    #>
    param([string]$BaseDir, [string]$Target)

    $b = $BaseDir
    if (-not $b.EndsWith('\')) { $b += '\' }

    try {
        $baseUri   = New-Object System.Uri($b)
        $targetUri = New-Object System.Uri($Target)
        $rel = $baseUri.MakeRelativeUri($targetUri).ToString()
        $rel = [System.Uri]::UnescapeDataString($rel)
    }
    catch {
        return $null
    }

    if ($rel -match '^(file:|[A-Za-z]:)') { return $null }   # 跨盘,无法相对
    return ($rel -replace '\\', '/')
}

if (-not (Test-Path -LiteralPath $Root -PathType Container)) {
    Write-Host "目录不存在: $Root" -ForegroundColor Red
    exit 1
}

$Root = (Resolve-Path -LiteralPath $Root).Path

Write-Host ""
Write-Host "扫描目录: $Root" -ForegroundColor Cyan
Write-Host ("模式: " + $(if ($Apply) { "写入(会改文件)" } else { "只诊断(不改文件)" })) -ForegroundColor Cyan
Write-Host ""

$mdFiles = @(Get-ChildItem -LiteralPath $Root -Recurse -Filter *.md -File -ErrorAction SilentlyContinue)
if ($mdFiles.Count -eq 0) {
    Write-Host "没找到 .md 文件。" -ForegroundColor Yellow
    exit 0
}

# ![](path) 或 ![](path "title")
$pattern = [regex]'!\[([^\]]*)\]\(([^)\s]+)(\s+"[^"]*")?\)'

$total = 0; $nAbs = 0; $nRel = 0; $nUrl = 0; $nB64 = 0
$nMissing = 0; $nFixed = 0; $nCross = 0; $changedFiles = 0

$report  = New-Object System.Collections.Generic.List[string]
$missing = New-Object System.Collections.Generic.List[string]

foreach ($f in $mdFiles) {
    $text = [System.IO.File]::ReadAllText($f.FullName)
    $ms = $pattern.Matches($text)
    if ($ms.Count -eq 0) { continue }

    $dir = $f.DirectoryName
    $newText = $text

    for ($i = $ms.Count - 1; $i -ge 0; $i--) {
        $m     = $ms[$i]
        $alt   = $m.Groups[1].Value
        $src   = $m.Groups[2].Value
        $title = $m.Groups[3].Value
        $total++

        if ($src -match '^(https?:)?//') { $nUrl++; continue }
        if ($src -match '^data:')        { $nB64++; continue }
        if ($src -notmatch '^(file:///|[A-Za-z]:[\\/]|\\\\)') { $nRel++; continue }

        # 规范化成本地绝对路径
        $abs = $src
        if ($abs -match '^file:///') {
            $abs = $abs -replace '^file:///', ''
            try { $abs = [System.Uri]::UnescapeDataString($abs) } catch { }
        }
        $abs = $abs -replace '/', '\'

        if (-not (Test-Path -LiteralPath $abs -PathType Leaf)) {
            $nMissing++
            $missing.Add($f.FullName + "`n          引用: " + $src)
            continue
        }

        $nAbs++
        $rel = Get-RelPath -BaseDir $dir -Target $abs
        if ($null -eq $rel) {
            $nCross++
            $missing.Add($f.FullName + "`n          [跨盘] " + $src)
            continue
        }
        if ($rel -notmatch '^\.\.?/') { $rel = './' + $rel }

        $newRef = '![' + $alt + '](' + $rel + $title + ')'
        $newText = $newText.Remove($m.Index, $m.Length).Insert($m.Index, $newRef)

        $report.Add($f.Name + "`n        原:  " + $src + "`n        新:  " + $rel)
        $nFixed++
    }

    if ($Apply -and $newText -ne $text) {
        $enc = New-Object System.Text.UTF8Encoding($false)
        [System.IO.File]::WriteAllText($f.FullName, $newText, $enc)
        $changedFiles++
    }
}

Write-Host "===== 统计 =====" -ForegroundColor Cyan
Write-Host ("md 文件数             : {0}" -f $mdFiles.Count)
Write-Host ("图片引用总数          : {0}" -f $total)
Write-Host ("  已是相对路径(正常)  : {0}" -f $nRel) -ForegroundColor Green
Write-Host ("  网络图片(跳过)      : {0}" -f $nUrl) -ForegroundColor DarkGray
Write-Host ("  Base64(跳过)        : {0}" -f $nB64) -ForegroundColor DarkGray
Write-Host ("  绝对路径(要修)      : {0}" -f $nAbs) -ForegroundColor Yellow
Write-Host ("  绝对路径但文件丢失  : {0}" -f $nMissing) -ForegroundColor Red
if ($nCross -gt 0) {
    Write-Host ("  跨盘符(无法相对)    : {0}" -f $nCross) -ForegroundColor Red
}
if ($Apply) {
    Write-Host ("已写入修改的文件      : {0}" -f $changedFiles) -ForegroundColor Green
}
Write-Host ""

if ($report.Count -gt 0) {
    Write-Host "===== 要改的引用 =====" -ForegroundColor Yellow
    foreach ($line in $report) { Write-Host $line }
    Write-Host ""
}

if ($missing.Count -gt 0) {
    Write-Host "===== 脚本不会动这些(文件找不到) =====" -ForegroundColor Red
    foreach ($line in $missing) { Write-Host $line -ForegroundColor Red }
    Write-Host ""
    Write-Host "图片文件已经不在原位置:要么把它找回来,要么重新截图粘贴一次。" -ForegroundColor Yellow
    Write-Host ""
}

if (-not $Apply -and $nFixed -gt 0) {
    Write-Host "确认无误后,加 -Apply 真正写入:" -ForegroundColor Cyan
    Write-Host ('  .\图片路径转相对.ps1 -Root "' + $Root + '" -Apply') -ForegroundColor Cyan
    Write-Host ""
}
