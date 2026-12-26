package screentr

import (
	"encoding/json"
	"errors"
	"strings"
)

// Line is a line of text in the picture, with where it is (picture points).
type Line struct {
	Text string  `json:"t"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// ErrNoEnglish means Windows has no English reader installed.
var ErrNoEnglish = errors.New("Windows has no English text reader")

// ocrScript reads the text of the picture in %SB_TR_PIC% with Windows' own
// reader (free, on this PC, in every Windows 10 and 11).
const ocrScript = `$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object Text.UTF8Encoding $false
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null=[Windows.Storage.StorageFile,Windows.Storage,ContentType=WindowsRuntime]
$null=[Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]
$null=[Windows.Graphics.Imaging.BitmapDecoder,Windows.Graphics,ContentType=WindowsRuntime]
$null=[Windows.Graphics.Imaging.SoftwareBitmap,Windows.Graphics,ContentType=WindowsRuntime]
$null=[Windows.Globalization.Language,Windows.Globalization,ContentType=WindowsRuntime]
$ask=([WindowsRuntimeSystemExtensions].GetMethods()|Where-Object{$_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'})[0]
function Wait-Op($op,$type){$k=$ask.MakeGenericMethod($type).Invoke($null,@($op));$null=$k.Wait(20000);$k.Result}
$lang=[Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages|Where-Object{$_.LanguageTag -like 'en*'}|Select-Object -First 1
if(-not $lang){'{"error":"lang"}';exit}
$eng=[Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($lang)
$file=Wait-Op ([Windows.Storage.StorageFile]::GetFileFromPathAsync($env:SB_TR_PIC)) ([Windows.Storage.StorageFile])
$st=Wait-Op ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$dec=Wait-Op ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($st)) ([Windows.Graphics.Imaging.BitmapDecoder])
$most=[double][Windows.Media.Ocr.OcrEngine]::MaxImageDimension
$k=1.0; if($dec.PixelHeight -le 1200){$k=2.0}
$k=[Math]::Min($k,$most/[Math]::Max($dec.PixelWidth,$dec.PixelHeight))
$tf=New-Object Windows.Graphics.Imaging.BitmapTransform
$tf.ScaledWidth=[uint32][Math]::Floor($dec.PixelWidth*$k); $tf.ScaledHeight=[uint32][Math]::Floor($dec.PixelHeight*$k)
$tf.InterpolationMode=[Windows.Graphics.Imaging.BitmapInterpolationMode]::Cubic
$bmp=Wait-Op ($dec.GetSoftwareBitmapAsync([Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8,[Windows.Graphics.Imaging.BitmapAlphaMode]::Premultiplied,$tf,[Windows.Graphics.Imaging.ExifOrientationMode]::IgnoreExifOrientation,[Windows.Graphics.Imaging.ColorManagementMode]::DoNotColorManage)) ([Windows.Graphics.Imaging.SoftwareBitmap])
$res=Wait-Op ($eng.RecognizeAsync($bmp)) ([Windows.Media.Ocr.OcrResult])
$out=@(foreach($l in $res.Lines){$a=1e9;$b=1e9;$c=0;$d=0
foreach($w in $l.Words){$r=$w.BoundingRect;$a=[Math]::Min($a,$r.X);$b=[Math]::Min($b,$r.Y);$c=[Math]::Max($c,$r.X+$r.Width);$d=[Math]::Max($d,$r.Y+$r.Height)}
@{t=$l.Text;x=[Math]::Round($a/$k,1);y=[Math]::Round($b/$k,1);w=[Math]::Round(($c-$a)/$k,1);h=[Math]::Round(($d-$b)/$k,1)}})
$st.Dispose()
ConvertTo-Json -Compress -InputObject @{lines=$out}
`

// ParseLines reads what the script says.
func ParseLines(b []byte) ([]Line, error) {
	s := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	i := strings.Index(s, "{")
	if i < 0 {
		return nil, errors.New("the text reader said nothing: " + s)
	}
	var v struct {
		Error string `json:"error"`
		Lines []Line `json:"lines"`
	}
	if err := json.Unmarshal([]byte(s[i:]), &v); err != nil {
		if len(s) > 300 {
			s = s[:300]
		}
		return nil, errors.New("the text reader: " + s)
	}
	if v.Error == "lang" {
		return nil, ErrNoEnglish
	}
	return v.Lines, nil
}
