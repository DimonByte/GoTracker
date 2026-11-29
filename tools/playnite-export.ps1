# Export your Playnite library for GoTracker.
#
# How to run (Playnite 10):
#   Playnite → main menu (☰) → Extensions → Interactive SDK PowerShell
#   then paste this whole script and press Enter.
# It writes playnite-export.json to your Desktop. Import it in GoTracker:
#   Import & Sync → From a file → Playnite.
#
# Nothing in Playnite is changed; the script only reads $PlayniteApi.Database.

$out = Join-Path ([Environment]::GetFolderPath("Desktop")) "playnite-export.json"
function Get-Names($list) { if ($list) { @($list | ForEach-Object { $_.Name }) } else { @() } }
function Get-File($path) {
    if (-not $path) { return "" }
    if ($path -like "http*") { return $path }
    return $PlayniteApi.Database.GetFullFilePath($path)
}

$games = foreach ($g in $PlayniteApi.Database.Games) {
    [pscustomobject]@{
        Id               = $g.Id.ToString()
        Name             = $g.Name
        Platforms        = Get-Names $g.Platforms
        Source           = if ($g.Source) { $g.Source.Name } else { "" }
        PluginId         = $g.PluginId.ToString()
        GameId           = $g.GameId
        Playtime         = $g.Playtime          # seconds
        PlayCount        = $g.PlayCount
        Added            = $g.Added
        LastActivity     = $g.LastActivity
        CompletionStatus = if ($g.CompletionStatus) { $g.CompletionStatus.Name } else { "" }
        Favorite         = $g.Favorite
        Hidden           = $g.Hidden
        IsInstalled      = $g.IsInstalled
        InstallDirectory = $g.InstallDirectory
        ReleaseYear      = $g.ReleaseYear
        UserScore        = $g.UserScore         # 0-100
        CommunityScore   = $g.CommunityScore
        CriticScore      = $g.CriticScore
        Genres           = Get-Names $g.Genres
        Developers       = Get-Names $g.Developers
        Publishers       = Get-Names $g.Publishers
        Tags             = Get-Names $g.Tags
        Series           = Get-Names $g.Series
        AgeRatings       = Get-Names $g.AgeRatings
        Description      = $g.Description
        Notes            = $g.Notes
        Links            = if ($g.Links) { @($g.Links | ForEach-Object { $_.Url }) } else { @() }
        CoverImage       = Get-File $g.CoverImage
        BackgroundImage  = Get-File $g.BackgroundImage
    }
}

$games | ConvertTo-Json -Depth 4 | Out-File -Encoding utf8 $out
$PlayniteApi.Dialogs.ShowMessage("Exported $($games.Count) games to $out")
