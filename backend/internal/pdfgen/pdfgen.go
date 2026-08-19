// Package pdfgen предоставляет функции для генерации PDF-документов.
// Используется для формирования счётов на продление подписки.
//
// Для корректного отображения кириллицы на любой платформе (Windows, Linux)
// применяется встроенный UTF-8/TrueType шрифт (DejaVu Sans), внедряемый в
// бинарник через go:embed. gofpdf самостоятельно собирает использованные
// глифы и подрезает шрифт под них — отдельный codepage-переводчик не требуется
// (UnicodeTranslatorFromDescriptor ломает кириллицу через cp1252).
package pdfgen

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"time"

	gofpdf "github.com/jung-kurt/gofpdf"
)

//go:embed fonts/DejaVuSansCondensed.ttf
var dejaVuSansRegular []byte

//go:embed fonts/DejaVuSansCondensed-Bold.ttf
var dejaVuSansBold []byte

// InvoiceData содержит данные для генерации счёта
type InvoiceData struct {
	// Данные поставщика
	SupplierName       string
	SupplierINN        string
	SupplierKPP        string
	SupplierBankName   string
	SupplierBIK        string
	SupplierAccount    string
	SupplierCorrAcc    string
	SupplierVATNote    string // Текстовая строка по НДС ("Без НДС", "НДС 20%" и т.п.)

	// Данные покупателя (предприятия)
	CustomerName       string
	CustomerINN        string
	CustomerKPP        string
	CustomerLegalAddr  string
	CustomerBankName   string
	CustomerBIK        string
	CustomerAccount    string
	CustomerCorrAcc    string

	// Данные счёта
	InvoiceNumber      string
	InvoiceDate        time.Time
	ServiceDescription string // Описание услуги/подписки
	Amount             float64 // Сумма без копеек
	VATAmount          *float64 // Сумма НДС (если есть)
	TotalAmount        float64 // Итоговая сумма
}

// BuildInvoicePDF генерирует PDF-счёт на основе данных.
func BuildInvoicePDF(data InvoiceData) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("DejaVu", "", dejaVuSansRegular)
	pdf.AddUTF8FontFromBytes("DejaVu", "B", dejaVuSansBold)

	margin := 15.0
	pageWidth := 210.0
	contentWidth := pageWidth - 2*margin

	pdf.AddPage()
	y := margin

	// ——— Заголовок ———
	pdf.SetFont("DejaVu", "B", 16)
	pdf.SetXY(margin, y)
	pdf.CellFormat(0, 10, fmt.Sprintf("СЧЁТ № %s", data.InvoiceNumber), "", 0, "C", false, 0, "")
	y += 14
	pdf.SetFont("DejaVu", "", 12)
	pdf.SetXY(margin, y)
	pdf.CellFormat(0, 8, "от "+data.InvoiceDate.Format("02.01.2006"), "", 0, "C", false, 0, "")
	y += 12

	// ——— Поставщик ———
	pdf.SetFont("DejaVu", "B", 9)
	pdf.SetXY(margin, y)
	pdf.CellFormat(0, 6, "Поставщик:", "", 0, "L", false, 0, "")
	y += 6
	pdf.SetFont("DejaVu", "", 9)
	for _, l := range supplierLines(data) {
		pdf.SetXY(margin, y)
		pdf.CellFormat(contentWidth, 4.5, l, "", 0, "L", false, 0, "")
		y += 4.5
	}
	y += 8

	// ——— Покупатель ———
	pdf.SetFont("DejaVu", "B", 9)
	pdf.SetXY(margin, y)
	pdf.CellFormat(0, 6, "Покупатель:", "", 0, "L", false, 0, "")
	y += 6
	pdf.SetFont("DejaVu", "", 9)
	for _, l := range customerLines(data) {
		pdf.SetXY(margin, y)
		pdf.CellFormat(contentWidth, 4.5, l, "", 0, "L", false, 0, "")
		y += 4.5
	}
	y += 10

	// ——— Таблица ———
	nameWidth := contentWidth - 90
	pdf.SetFont("DejaVu", "B", 8)
	pdf.SetXY(margin, y)
	pdf.CellFormat(nameWidth, 7, "Наименование", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 7, "Кол-во", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 7, "Цена, руб.", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 7, "Сумма, руб.", "1", 0, "C", false, 0, "")
	y += 7

	pdf.SetFont("DejaVu", "", 8)
	pdf.SetXY(margin, y)
	pdf.CellFormat(nameWidth, 7, data.ServiceDescription, "1", 0, "L", false, 0, "")
	pdf.CellFormat(30, 7, "1", "1", 0, "C", false, 0, "")
	pdf.CellFormat(30, 7, fmt.Sprintf("%.2f", data.Amount), "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 7, fmt.Sprintf("%.2f", data.TotalAmount), "1", 0, "R", false, 0, "")
	y += 7

	// Итог
	pdf.SetFont("DejaVu", "B", 8)
	pdf.SetXY(margin, y)
	pdf.CellFormat(nameWidth+30, 7, "Итого:", "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 7, fmt.Sprintf("%.2f", data.TotalAmount), "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 7, "", "1", 0, "R", false, 0, "")
	y += 7

	if data.VATAmount != nil {
		pdf.SetXY(margin, y)
		pdf.CellFormat(nameWidth+30, 7, fmt.Sprintf("НДС (%s):", data.SupplierVATNote), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 7, fmt.Sprintf("%.2f", *data.VATAmount), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 7, "", "1", 0, "R", false, 0, "")
		y += 7
	}

	// Всего к оплате
	pdf.SetXY(margin, y)
	pdf.CellFormat(nameWidth+30, 7, fmt.Sprintf("Всего к оплате (%s):", data.SupplierVATNote), "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 7, fmt.Sprintf("%.2f", data.TotalAmount), "1", 0, "R", false, 0, "")
	pdf.CellFormat(30, 7, "", "1", 0, "R", false, 0, "")
	y += 12

	// ——— Сумма прописью ———
	pdf.SetFont("DejaVu", "", 9)
	pdf.SetXY(margin, y)
	pdf.MultiCell(contentWidth, 4.5, "Сумма прописью: "+rubInWords(data.TotalAmount), "", "L", false)
	y = pdf.GetY()
	if data.VATAmount != nil {
		y += 2
		pdf.SetXY(margin, y)
		pdf.MultiCell(contentWidth, 4.5, "В том числе НДС: "+rubInWords(*data.VATAmount), "", "L", false)
		y = pdf.GetY()
	}
	y += 4

	// ——— Примечание ———
	pdf.SetFont("DejaVu", "", 8)
	pdf.SetXY(margin, y)
	note := "Оплата данного счёта означает согласие с условиями поставки товара (выполнения работ, оказания услуг).\nСчёт действителен в течение 10 (десяти) дней со дня выписки, если иное не указано в договоре."
	pdf.MultiCell(contentWidth, 4, note, "", "", false)
	y = pdf.GetY()
	y += 20

	// ——— Подписи ———
	pdf.SetX(margin)
	pdf.SetY(y)
	pdf.CellFormat(95, 6, "Руководитель ___________________", "", 0, "L", false, 0, "")
	pdf.CellFormat(0, 6, "Главный бухгалтер ___________________", "", 0, "L", false, 0, "")
	y += 20
	pdf.SetXY(margin, y)
	pdf.CellFormat(0, 8, "М.П.", "", 0, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("ошибка генерации PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func supplierLines(d InvoiceData) []string {
	var lines []string
	lines = append(lines, d.SupplierName)
	lines = append(lines, innKpp("ИНН", d.SupplierINN, "КПП", d.SupplierKPP))
	if d.SupplierBankName != "" {
		lines = append(lines, fmt.Sprintf("Банк: %s", d.SupplierBankName))
	}
	if d.SupplierAccount != "" {
		lines = append(lines, fmt.Sprintf("Расчётный счёт: %s", d.SupplierAccount))
	}
	if d.SupplierBIK != "" {
		lines = append(lines, fmt.Sprintf("БИК: %s", d.SupplierBIK))
	}
	if d.SupplierCorrAcc != "" {
		lines = append(lines, fmt.Sprintf("Корреспондентский счёт: %s", d.SupplierCorrAcc))
	}
	return nonEmpty(lines)
}

func customerLines(d InvoiceData) []string {
	var lines []string
	lines = append(lines, d.CustomerName)
	lines = append(lines, innKpp("ИНН", d.CustomerINN, "КПП", d.CustomerKPP))
	if d.CustomerLegalAddr != "" {
		lines = append(lines, fmt.Sprintf("Адрес: %s", d.CustomerLegalAddr))
	}
	if d.CustomerBankName != "" {
		lines = append(lines, fmt.Sprintf("Банк: %s", d.CustomerBankName))
	}
	if d.CustomerAccount != "" {
		lines = append(lines, fmt.Sprintf("Расчётный счёт: %s", d.CustomerAccount))
	}
	if d.CustomerBIK != "" {
		lines = append(lines, fmt.Sprintf("БИК: %s", d.CustomerBIK))
	}
	if d.CustomerCorrAcc != "" {
		lines = append(lines, fmt.Sprintf("Корреспондентский счёт: %s", d.CustomerCorrAcc))
	}
	return nonEmpty(lines)
}

func nonEmpty(lines []string) []string {
	out := lines[:0]
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func innKpp(innLabel, inn, kppLabel, kpp string) string {
	out := ""
	if inn != "" {
		out += fmt.Sprintf("%s %s", innLabel, inn)
	}
	if kpp != "" {
		out += fmt.Sprintf("  %s %s", kppLabel, kpp)
	}
	return strings.TrimSpace(out)
}

// ─────────────────────────────────────────────────────────────────────────
// Сумма прописью (РФ)
// ─────────────────────────────────────────────────────────────────────────

var (
	onesM     = [...]string{"", "один", "два", "три", "четыре", "пять", "шесть", "семь", "восемь", "девять", "десять", "одиннадцать", "двенадцать", "тринадцать", "четырнадцать", "пятнадцать", "шестнадцать", "семнадцать", "восемнадцать", "девятнадцать"}
	onesF     = [...]string{"", "одна", "две", "три", "четыре", "пять", "шесть", "семь", "восемь", "девять"}
	tensW     = [...]string{"", "десять", "двадцать", "тридцать", "сорок", "пятьдесят", "шестьдесят", "семьдесят", "восемьдесят", "девяносто"}
	hundredsW = [...]string{"", "сто", "двести", "триста", "четыреста", "пятьсот", "шестьсот", "семьсот", "восемьсот", "девятьсот"}
)

type wGroup struct {
	val      int64
	sing     string
	plur2    string
	plur5    string
	feminine bool
}

var rubGroups = []wGroup{
	{1_000_000_000, "миллиард", "миллиарда", "миллиардов", false},
	{1_000_000, "миллион", "миллиона", "миллионов", false},
	{1000, "тысяча", "тысячи", "тысяч", true},
	{1, "", "", "", false},
}

// rubInWords возвращает сумму прописью, например "Двадцать одна тысяча рублей 00 копеек".
func rubInWords(amount float64) string {
	rub := int64(amount)
	kop := int64((amount - float64(rub) + 0.00001) * 100)

	words := numInWords(rub)
	rubWord := declWord(int(rub), "рубль", "рубля", "рублей")
	if words == "" {
		words = "Ноль"
	} else {
		words = capitalize(words)
	}
	kopStr := "00 копеек"
	if kop > 0 {
		kopStr = fmt.Sprintf("%02d %s", kop, declWord(int(kop), "копейка", "копейки", "копеек"))
	}
	return fmt.Sprintf("%s %s %s", words, rubWord, kopStr)
}

func numInWords(n int64) string {
	if n == 0 {
		return ""
	}
	var parts []string
	for _, g := range rubGroups {
		q := (n / g.val) % 1000
		if q == 0 {
			continue
		}
		parts = append(parts, numInThree(int(q), g.feminine))
		if g.val != 1 {
			parts = append(parts, declWord(int(q), g.sing, g.plur2, g.plur5))
		}
	}
	return strings.Join(parts, " ")
}

// numInThree переводит число 0..999 в словесную форму.
func numInThree(n int, feminine bool) string {
	h := n / 100
	r := n % 100
	out := hundredsW[h]
	if r == 0 {
		return strings.TrimSpace(out)
	}
	if r < 10 {
		if feminine {
			out += " " + onesF[r]
		} else {
			out += " " + onesM[r]
		}
	} else if r < 20 {
		out += " " + onesM[r]
	} else {
		t := r / 10
		u := r % 10
		out += " " + tensW[t]
		if u != 0 {
			if feminine {
				out += " " + onesF[u]
			} else {
				out += " " + onesM[u]
			}
		}
	}
	return strings.TrimSpace(out)
}

// declWord возвращает правильную форму слова для числа.
func declWord(n int, sing, plur2, plur5 string) string {
	n = n % 100
	if n >= 11 && n <= 14 {
		return plur5
	}
	switch n % 10 {
	case 1:
		return sing
	case 2, 3, 4:
		return plur2
	default:
		return plur5
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'а' && r[0] <= 'я' {
		r[0] -= 32
	}
	return string(r)
}