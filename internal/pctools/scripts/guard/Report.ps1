# PCGuard - Report.ps1
# Builds the Arabic HTML report from the scan results. Only formatting, no system access.

function ConvertTo-ArHtml([string]$Text) {
    # Arabic text; lines that start with the section sign are English on-screen labels shown on their own line.
    if (-not $Text) { return '' }
    $sb = New-Object System.Text.StringBuilder
    foreach ($line in ($Text -split "`n")) {
        if ($line.StartsWith([string][char]0x00A7)) {
            [void]$sb.Append('<div class="en" dir="ltr">' + [System.Net.WebUtility]::HtmlEncode($line.Substring(1)) + '</div>')
        } elseif ($line.Trim()) {
            [void]$sb.Append('<div>' + [System.Net.WebUtility]::HtmlEncode($line) + '</div>')
        }
    }
    return $sb.ToString()
}

function ConvertTo-LtrHtml([string]$Text) {
    if (-not $Text) { return '' }
    return (([System.Net.WebUtility]::HtmlEncode($Text)) -replace "`r?`n", '<br>')
}

$script:ValueAr = @{ ok = 'سليم'; critical = 'حرج'; high = 'عالي'; medium = 'متوسط'; low = 'منخفض'; info = 'للعلم'; missing = 'ملف محذوف'
    genuine = 'أصلي'; 'NOT SIGNED' = 'غير موقّع!'; 'signer differs' = 'موقّع من شركة ثانية'; clean = 'سليم'; INJECTED = 'معدّل!'
    'own app' = 'برنامجك'; 'malware/adware' = 'ضار'; proxyware = 'يشارك الإنترنت'; 'remote access' = 'تحكم عن بعد'; unwanted = 'غير مرغوب'; 'cheat tool' = 'أداة غش' }

function New-HtmlTable($Rows, $Columns, [string]$Empty = 'ما فيه شي.') {
    # $Columns: ordered dictionary  propertyName -> Arabic header
    $rowsArr = @($Rows | Where-Object { $_ -ne $null })
    if ($rowsArr.Count -eq 0) { return '<p class="muted">' + [System.Net.WebUtility]::HtmlEncode($Empty) + '</p>' }
    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append('<div class="tablewrap"><table><thead><tr>')
    foreach ($k in $Columns.Keys) { [void]$sb.Append('<th>' + [System.Net.WebUtility]::HtmlEncode([string]$Columns[$k]) + '</th>') }
    [void]$sb.Append('</tr></thead><tbody>')
    foreach ($r in $rowsArr) {
        [void]$sb.Append('<tr>')
        foreach ($k in $Columns.Keys) {
            $v = $null
            if ($r -is [System.Collections.IDictionary]) { $v = $r[$k] } else { $v = $r.$k }
            if ($v -is [bool]) { if ($v) { $v = 'نعم' } else { $v = 'لا' } }
            $s = [string]$v
            if ($script:ValueAr.ContainsKey($s)) { $s = $script:ValueAr[$s] }
            if ($s -match '^https?://\S+$') {
                [void]$sb.Append('<td dir="ltr"><a href="' + [System.Net.WebUtility]::HtmlEncode($s) + '" target="_blank" rel="noopener">' + [System.Net.WebUtility]::HtmlEncode($s) + '</a></td>')
            } else {
                [void]$sb.Append('<td dir="auto">' + (ConvertTo-LtrHtml $s) + '</td>')
            }
        }
        [void]$sb.Append('</tr>')
    }
    [void]$sb.Append('</tbody></table></div>')
    return $sb.ToString()
}

function New-FindingCard($f) {
    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append('<div class="card sev-' + $f.Severity + '">')
    [void]$sb.Append('<div class="card-head"><span class="badge">' + [System.Net.WebUtility]::HtmlEncode($f.SeverityAr) + '</span>')
    [void]$sb.Append('<span class="title">' + [System.Net.WebUtility]::HtmlEncode($f.Title) + '</span>')
    [void]$sb.Append('<span class="fid" dir="ltr">' + $f.Id + '</span></div>')
    if ($f.Why) { [void]$sb.Append('<div class="why">' + (ConvertTo-ArHtml $f.Why) + '</div>') }
    if ($f.Item) { [void]$sb.Append('<div class="item" dir="ltr">' + (ConvertTo-LtrHtml $f.Item) + '</div>') }
    if ($f.Advice) { [void]$sb.Append('<div class="advice"><b>شنو تسوي:</b>' + (ConvertTo-ArHtml $f.Advice) + '</div>') }
    if ($f.Fix) { [void]$sb.Append('<div class="fix">&#x1F527; يقدر برنامج الإصلاح يسوي: <b>' + [System.Net.WebUtility]::HtmlEncode($f.FixAr) + '</b></div>') }
    elseif ($f.Severity -eq 'info' -or $f.FixAr -eq 'ما يحتاج إصلاح' -or (-not $f.Advice -and -not $f.FixAr)) { [void]$sb.Append('<div class="fix">&#x2705; ما يحتاج إصلاح</div>') }
    else { [void]$sb.Append('<div class="fix">&#x270B; تسويه بنفسك (الخطوات فوق). يطلع في برنامج الإصلاح باللون الرمادي.</div>') }
    [void]$sb.Append('</div>')
    return $sb.ToString()
}

function Build-ReportHtml($Meta, $Findings, $Inv, $Changes) {
    $enc = { param($s) [System.Net.WebUtility]::HtmlEncode([string]$s) }
    $c = $Meta.Counts
    $statusClass = 'ok'; $statusText = 'جهازك سليم، ما لقيت مشاكل مهمة.'
    if ($c.critical -gt 0) { $statusClass = 'critical'; $statusText = 'لقيت مشاكل خطيرة. شغّل برنامج الإصلاح بأسرع وقت.' }
    elseif ($c.high -gt 0) { $statusClass = 'high'; $statusText = 'لقيت مشاكل مهمة تحتاج تتعامل معها.' }
    elseif ($c.medium -gt 0) { $statusClass = 'medium'; $statusText = 'لقيت أشياء تستاهل تنتبه لها، بس مو خطيرة.' }

    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append(@'
<!DOCTYPE html>
<html lang="ar" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>تقرير فحص الجهاز - PCGuard</title>
<style>
:root{--bg:#f6f7f9;--card:#fff;--ink:#1d2433;--muted:#667085;--line:#e4e7ec;--crit:#b42318;--high:#dc6803;--med:#ca8504;--low:#2e90fa;--info:#667085;--ok:#079455}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--ink);font-family:"Segoe UI",Tahoma,Arial,sans-serif;font-size:16px;line-height:1.7}
.wrap{max-width:1050px;margin:0 auto;padding:24px 18px 60px}
h1{font-size:28px;margin:0 0 4px}
h2{font-size:22px;margin:34px 0 12px;padding-bottom:6px;border-bottom:2px solid var(--line)}
h3{font-size:18px;margin:22px 0 10px;color:#344054}
.meta{color:var(--muted);font-size:14px}
.meta span{display:inline-block;margin-left:14px}
.status{margin:18px 0;padding:18px 20px;border-radius:14px;color:#fff;font-size:20px;font-weight:700}
.status.critical{background:var(--crit)}.status.high{background:var(--high)}.status.medium{background:var(--med)}.status.ok{background:var(--ok)}
.chips{display:flex;flex-wrap:wrap;gap:10px;margin:8px 0 6px}
.chip{background:var(--card);border:1px solid var(--line);border-radius:999px;padding:6px 14px;font-weight:600}
.chip i{font-style:normal;display:inline-block;width:10px;height:10px;border-radius:50%;margin-left:7px}
.next{background:#eef4ff;border:1px solid #c7d7fe;border-radius:12px;padding:14px 18px;margin:16px 0}
.next ol{margin:6px 0 0;padding-right:22px}
.card{background:var(--card);border:1px solid var(--line);border-right:6px solid var(--info);border-radius:12px;padding:14px 16px;margin:12px 0;box-shadow:0 1px 2px rgba(16,24,40,.04)}
.card.sev-critical{border-right-color:var(--crit)}.card.sev-high{border-right-color:var(--high)}.card.sev-medium{border-right-color:var(--med)}.card.sev-low{border-right-color:var(--low)}
.card-head{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.badge{color:#fff;border-radius:6px;padding:1px 10px;font-size:14px;font-weight:700;background:var(--info)}
.sev-critical .badge{background:var(--crit)}.sev-high .badge{background:var(--high)}.sev-medium .badge{background:var(--med)}.sev-low .badge{background:var(--low)}
.title{font-weight:700;font-size:17px}
.fid{margin-right:auto;color:var(--muted);font-size:13px;font-family:Consolas,monospace}
.why{margin-top:8px}
.item{margin-top:10px;background:#f2f4f7;border-radius:8px;padding:8px 12px;font-family:Consolas,"Courier New",monospace;font-size:13.5px;text-align:left;unicode-bidi:isolate;overflow-wrap:anywhere}
.advice{margin-top:10px;background:#ecfdf3;border-radius:8px;padding:8px 12px}
.fix{margin-top:10px;color:#344054;font-size:15px}
.en{font-family:Consolas,"Courier New",monospace;background:#f2f4f7;border-radius:6px;padding:2px 10px;margin:5px 0;display:table;text-align:left;direction:ltr;unicode-bidi:isolate}
.muted{color:var(--muted)}
details{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:10px 16px;margin:12px 0}
summary{cursor:pointer;font-weight:700;font-size:17px}
.tablewrap{overflow-x:auto;margin:8px 0}
table{border-collapse:collapse;width:100%;background:var(--card);font-size:14px}
th,td{border:1px solid var(--line);padding:6px 9px;vertical-align:top}
th{background:#f2f4f7;text-align:right;white-space:nowrap}
td[dir=auto]{unicode-bidi:plaintext}
td a{color:#1570ef}
ul.tips li{margin:6px 0}
footer{margin-top:40px;color:var(--muted);font-size:13px}
</style></head><body><div class="wrap">
'@)
    [void]$sb.Append('<h1>تقرير فحص الجهاز</h1>')
    [void]$sb.Append('<div class="meta"><span>الجهاز: <b dir="ltr">' + (& $enc $Meta.Computer) + '</b></span><span>التاريخ: <b dir="ltr">' + (& $enc ($Meta.Finished -replace 'T', '  ')) + '</b></span><span>مدة الفحص: ' + $Meta.Minutes + ' دقيقة</span></div>')
    [void]$sb.Append('<div class="status ' + $statusClass + '">' + (& $enc $statusText) + '</div>')
    [void]$sb.Append('<div class="chips">')
    foreach ($pair in @(@('critical', 'حرج', '--crit'), @('high', 'عالي', '--high'), @('medium', 'متوسط', '--med'), @('low', 'منخفض', '--low'), @('info', 'للعلم', '--info'))) {
        [void]$sb.Append('<span class="chip"><i style="background:var(' + $pair[2] + ')"></i>' + $pair[1] + ': ' + $c[$pair[0]] + '</span>')
    }
    [void]$sb.Append('</div>')
    [void]$sb.Append('<div class="next"><b>الخطوات الجاية:</b><ol>')
    [void]$sb.Append('<li>اقرا المشاكل تحت. كل مشكلة مكتوب جنبها ليش هي خطيرة.</li>')
    [void]$sb.Append('<li>عشان تصلحها، شغّل ملف <b>2- إصلاح المشاكل</b> من مجلد البرنامج، واختار اللي تبي تصلحه. ما ينمسح شي بدون موافقتك، وكل شي ينحفظ له نسخة احتياطية.</li>')
    [void]$sb.Append('<li>إذا تبي Claude يقرا التقرير ويشرح لك، أرسل له هذا الملف من مجلد التقرير:<div class="en" dir="ltr">report.json</div></li>')
    [void]$sb.Append('</ol></div>')

    $main = @($Findings | Where-Object { $_.Severity -ne 'info' })
    $infos = @($Findings | Where-Object { $_.Severity -eq 'info' })
    [void]$sb.Append('<h2>المشاكل اللي لقيتها (' + $main.Count + ')</h2>')
    if ($main.Count -eq 0) { [void]$sb.Append('<p>ما لقيت أي مشكلة. &#x2705;</p>') }
    foreach ($cat in $script:CatAr.Keys) {
        $inCat = @($main | Where-Object { $_.Category -eq $cat })
        if ($inCat.Count -eq 0) { continue }
        [void]$sb.Append('<h3>' + (& $enc $script:CatAr[$cat]) + ' (' + $inCat.Count + ')</h3>')
        foreach ($f in $inCat) { [void]$sb.Append((New-FindingCard $f)) }
    }
    if ($infos.Count) {
        [void]$sb.Append('<details><summary>معلومات للعلم (' + $infos.Count + ')</summary>')
        foreach ($f in $infos) { [void]$sb.Append((New-FindingCard $f)) }
        [void]$sb.Append('</details>')
    }

    # Accounts
    [void]$sb.Append('<h2>الحسابات والإيميلات الموجودة في جهازك</h2>')
    [void]$sb.Append('<p>هذي الحسابات مسجلة في متصفحاتك وبرامجك. البرنامج يقرا الأسماء والإيميلات بس، وما يقرا أي كلمة سر. لكل حساب، افتح صفحة الأمان وتأكد إن كل الأجهزة اللي فيها حقك.</p>')
    [void]$sb.Append((New-HtmlTable $Inv.accounts ([ordered]@{ Account = 'الحساب'; Where = 'وين موجود'; Type = 'النوع'; SecurityPage = 'صفحة الأمان' }) 'ما لقيت حسابات مسجلة.'))
    [void]$sb.Append('<h3>نصايح لحماية حساباتك</h3><ul class="tips">')
    [void]$sb.Append('<li>فعّل التحقق بخطوتين في كل حساب مهم (إيميل، ستيم، Discord، الألعاب).</li>')
    [void]$sb.Append('<li>في ستيم: إذا شكيت بشي، سجّل خروج من كل الأجهزة من صفحة الأمان، وغيّر كلمة السر. اسم الخيار:<div class="en" dir="ltr">Deauthorize all other devices</div></li>')
    [void]$sb.Append('<li>في Discord: تغيير كلمة السر يطلّع أي أحد داخل حسابك. المكان:<div class="en" dir="ltr">User Settings &gt; My Account &gt; Change Password</div></li>')
    [void]$sb.Append('<li>لا تحفظ كلمات السر في المتصفح إذا كان جهازك انخترق قبل. استخدم مدير كلمات سر، أو احفظها في تلفونك.</li>')
    [void]$sb.Append('</ul>')

    # Browsers & extensions
    [void]$sb.Append('<h2>تفاصيل الجهاز</h2>')
    [void]$sb.Append('<details><summary>المتصفحات والإضافات</summary>')
    [void]$sb.Append((New-HtmlTable $Inv.browsers ([ordered]@{ Browser = 'المتصفح'; Profile = 'الملف'; ProfileName = 'اسم الملف'; Accounts = 'الحساب المسجل'; DeveloperMode = 'وضع المطوّر' })))
    [void]$sb.Append((New-HtmlTable ($Inv.extensions | Sort-Object Browser, Name) ([ordered]@{ Browser = 'المتصفح'; Profile = 'الملف'; Name = 'الإضافة'; Version = 'الإصدار'; Enabled = 'شغالة'; FromStore = 'من المتجر'; RiskyPermissions = 'صلاحيات قوية'; Risk = 'التقييم'; Id = 'المعرّف' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>لانشرات الألعاب و Discord</summary>')
    [void]$sb.Append((New-HtmlTable $Inv.games ([ordered]@{ Name = 'البرنامج'; Status = 'الحالة'; Signer = 'الموقّع'; Path = 'المكان' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>البرامج اللي تشتغل تلقائياً</summary>')
    [void]$sb.Append((New-HtmlTable $Inv.startup ([ordered]@{ Name = 'الاسم'; Command = 'الأمر'; Signer = 'الموقّع'; Risk = 'التقييم' })))
    [void]$sb.Append('<h3>المهام المجدولة (غير Microsoft)</h3>')
    [void]$sb.Append((New-HtmlTable $Inv.tasks ([ordered]@{ Task = 'المهمة'; State = 'الحالة'; Command = 'الأمر'; Signer = 'الموقّع'; Risk = 'التقييم' })))
    [void]$sb.Append('<h3>الخدمات (غير Microsoft)</h3>')
    [void]$sb.Append((New-HtmlTable $Inv.services ([ordered]@{ Name = 'الخدمة'; Display = 'الاسم'; State = 'الحالة'; Start = 'التشغيل'; Signer = 'الموقّع'; Risk = 'التقييم' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>برامج تركّبت في آخر 30 يوم</summary>')
    [void]$sb.Append((New-HtmlTable $Inv.recentPrograms ([ordered]@{ Name = 'البرنامج'; Version = 'الإصدار'; Publisher = 'الشركة'; Installed = 'تاريخ التثبيت'; Tag = 'التصنيف' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>البرامج المتصلة بالإنترنت الحين</summary>')
    [void]$sb.Append((New-HtmlTable ($Inv.network | Sort-Object Connections -Descending) ([ordered]@{ Process = 'البرنامج'; Connections = 'عدد الاتصالات'; Remotes = 'متصل بـ'; Path = 'المكان' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>حماية Windows Defender</summary>')
    if ($Inv.defender) {
        $d = $Inv.defender
        $rows = @(
            [ordered]@{ K = 'Running mode'; V = $d.RunningMode }, [ordered]@{ K = 'Real-time protection'; V = $d.RealTime },
            [ordered]@{ K = 'Behavior monitoring'; V = $d.BehaviorMonitor }, [ordered]@{ K = 'Tamper Protection'; V = $d.TamperProtection },
            [ordered]@{ K = 'Signature age (days)'; V = $d.SignatureAgeDays }, [ordered]@{ K = 'PUA protection'; V = $d.PUAProtection },
            [ordered]@{ K = 'Other antivirus'; V = (@($d.OtherAntivirus) -join ', ') })
        [void]$sb.Append((New-HtmlTable $rows ([ordered]@{ K = 'الإعداد'; V = 'القيمة' })))
        [void]$sb.Append('<h3>اكتشافات Defender في آخر 30 يوم</h3>')
        [void]$sb.Append((New-HtmlTable $d.Detections30Days ([ordered]@{ Time = 'الوقت'; Threat = 'التهديد'; Files = 'الملفات' }) 'ما فيه اكتشافات.'))
    }
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>الأقراص والمشاركة والمستخدمين</summary>')
    [void]$sb.Append((New-HtmlTable $Inv.drives ([ordered]@{ Drive = 'القرص'; Label = 'الاسم'; SizeGB = 'الحجم GB'; FreeGB = 'الفاضي GB'; Owner = 'المالك' })))
    [void]$sb.Append('<h3>المجلدات المشاركة على الشبكة</h3>')
    [void]$sb.Append((New-HtmlTable $Inv.shares ([ordered]@{ Name = 'الاسم'; Path = 'المكان'; Access = 'الصلاحيات' }) 'ما فيه مجلدات مشاركة.'))
    [void]$sb.Append('<h3>حسابات المستخدمين في Windows</h3>')
    [void]$sb.Append((New-HtmlTable $Inv.localUsers ([ordered]@{ Name = 'الحساب'; Enabled = 'مفعّل'; Admin = 'مسؤول'; LastLogon = 'آخر دخول' })))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<details><summary>تغييرات من آخر فحص</summary>')
    if ($Inv.previousScan) { [void]$sb.Append('<p>مقارنة مع فحص يوم <b dir="ltr">' + (& $enc ($Inv.previousScan -replace 'T', ' ')) + '</b></p>') }
    else { [void]$sb.Append('<p class="muted">هذا أول فحص، فما فيه شي نقارن معه. الفحص الجاي بيبين لك أي شي جديد انضاف.</p>') }
    $chRows = @($Changes | ForEach-Object { [ordered]@{ What = $_.KindAr; Change = $(if ($_.Change -eq 'added') { 'انضاف' } elseif ($_.Change -eq 'updated') { 'تحدّث' } else { 'انحذف' }); Item = $_.Item } })
    [void]$sb.Append((New-HtmlTable $chRows ([ordered]@{ What = 'النوع'; Change = 'التغيير'; Item = 'التفاصيل' }) 'ما فيه تغييرات.'))
    [void]$sb.Append('</details>')

    [void]$sb.Append('<footer>PCGuard 1.3 — الفحص يقرا فقط وما يغيّر شي في جهازك. ملفات التقرير لـ Claude: report.json و findings.json</footer>')
    [void]$sb.Append('</div></body></html>')
    return $sb.ToString()
}
