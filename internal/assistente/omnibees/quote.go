package omnibees

import (
	"context"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var ErrNoPrices = errors.New("nenhum preço total confirmado na OmniBees")

var roomNames = map[string]string{
	"superluxo":        "Quarto Duplo Superluxo com Varanda e Vista Mar",
	"familia":          "Quarto Família Deluxe com Vista Mar",
	"duploVista":       "Quarto Duplo Deluxe com Varanda e Vista Mar",
	"triploVista":      "Quarto Triplo Deluxe com Varanda e Vista Mar",
	"triploDeluxe":     "Quarto Triplo Deluxe com Varanda",
	"duploDeluxe":      "Quarto Duplo Deluxe com Varanda",
	"quadruploDeluxe":  "Quarto Quadruplo Deluxe com Varanda",
	"quadruploVista":   "Quarto Quadruplo Deluxe com Varanda e Vista Mar",
	"duploVaranda":     "Quarto Duplo com Varanda",
	"triploVaranda":    "Quarto Triplo com Varanda",
	"triplo":           "Quarto Triplo",
	"quadruploVaranda": "Quarto Quádruplo Com Varanda",
	"quadruplo":        "Quarto Quádruplo",
	"duplo":            "Quarto Duplo",
}

type Search struct {
	URL      *url.URL
	CheckIn  time.Time
	CheckOut time.Time
	Adults   int
	Children int
	Ages     []int
	Discount int
}

func ParseLink(raw string, discount int) (Search, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "book.omnibees.com") || u.User != nil || u.Port() != "" || u.Path != "/hotelresults" {
		return Search{}, errors.New("envie um link HTTPS de resultados da OmniBees")
	}
	q := u.Query()
	if q.Get("q") != "17134" || q.Get("c") != "9224" || q.Get("currencyId") != "16" || q.Get("NRooms") != "1" {
		return Search{}, errors.New("o link precisa ser da busca do Hotel Paraíso Tropical, em reais e para um quarto")
	}
	checkIn, err := time.Parse("02012006", q.Get("CheckIn"))
	if err != nil || checkIn.Format("02012006") != q.Get("CheckIn") {
		return Search{}, errors.New("CheckIn inválido no link")
	}
	checkOut, err := time.Parse("02012006", q.Get("CheckOut"))
	if err != nil || checkOut.Format("02012006") != q.Get("CheckOut") || !checkOut.After(checkIn) {
		return Search{}, errors.New("CheckOut inválido no link")
	}
	adults, err := strconv.Atoi(q.Get("ad"))
	if err != nil || adults < 1 || adults > 5 {
		return Search{}, errors.New("quantidade de adultos inválida no link")
	}
	children, err := strconv.Atoi(q.Get("ch"))
	if err != nil || children < 0 || children > 4 || adults+children > 5 {
		return Search{}, errors.New("quantidade de crianças inválida no link")
	}
	ages := []int{}
	if strings.TrimSpace(q.Get("ag")) != "" {
		for _, item := range regexp.MustCompile(`[;,\s]+`).Split(strings.TrimSpace(q.Get("ag")), -1) {
			if item == "" {
				continue
			}
			age, err := strconv.Atoi(item)
			if err != nil || age < 0 || age > 17 {
				return Search{}, errors.New("idade infantil inválida no link")
			}
			ages = append(ages, age)
		}
	}
	if len(ages) != children {
		return Search{}, errors.New("o link não informa a idade de todas as crianças")
	}
	if discount < 0 || discount > 8 {
		return Search{}, errors.New("desconto deve ser de 0% a 8%")
	}
	return Search{URL: u, CheckIn: checkIn, CheckOut: checkOut, Adults: adults, Children: children, Ages: ages, Discount: discount}, nil
}

func Fetch(ctx context.Context, search Search) (string, error) {
	result, err := FetchResult(ctx, search)
	return result.Text, err
}

// FetchResult keeps category identities alongside the same verified totals used
// by the operator quote. Callers must never reconstruct categories from prose.
func FetchResult(ctx context.Context, search Search) (Result, error) {
	prices, availability, err := fetchQuoteData(ctx, search)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: FormatWithAvailability(search, prices, availability), Categories: CategoriesWithAvailability(search, prices, availability)}, nil
}

func fetchQuoteData(ctx context.Context, search Search) (map[string]int64, map[string]string, error) {
	if search.URL == nil {
		return nil, nil, errors.New("URL de orçamento ausente")
	}
	validated, err := ParseLink(search.URL.String(), search.Discount)
	if err != nil {
		return nil, nil, err
	}
	if validated.Adults != search.Adults || validated.Children != search.Children || !validated.CheckIn.Equal(search.CheckIn) || !validated.CheckOut.Equal(search.CheckOut) || fmt.Sprint(validated.Ages) != fmt.Sprint(search.Ages) {
		return nil, nil, errors.New("dados do orçamento divergem da URL")
	}
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Hostname(), "book.omnibees.com") {
			return errors.New("redirecionamento fora da OmniBees")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, search.URL.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; AssistenteParaiso/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("OmniBees respondeu HTTP %d", resp.StatusCode)
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		return nil, nil, errors.New("resposta da OmniBees não é HTML")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, (5<<20)+1))
	if err != nil {
		return nil, nil, err
	}
	if len(page) > 5<<20 {
		return nil, nil, errors.New("resposta da OmniBees maior que o limite de segurança")
	}
	prices, err := ExtractPrices(string(page))
	if err != nil {
		return nil, nil, err
	}
	availability, err := ExtractAvailability(string(page))
	if err != nil {
		return nil, nil, err
	}
	return prices, availability, nil
}

func ExtractPrices(page string) (map[string]int64, error) {
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	prices := map[string]int64{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			name := attr(n, "data-room-name")
			if name != "" && !hidden(n) {
				if total := findClass(n, "price-total-bold"); total != nil {
					if cents, ok := parseBRL(textContent(total)); ok {
						key := normalize(name)
						if current, exists := prices[key]; !exists || cents < current {
							prices[key] = cents
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	if len(prices) == 0 {
		if issue := restrictionFromPage(root); issue != nil {
			return nil, issue
		}
		return nil, ErrNoPrices
	}
	return prices, nil
}

// ExtractAvailability reads only OmniBees' room-specific scarcity label. The
// absence of room_left means there is no scarcity claim to show.
func ExtractAvailability(page string) (map[string]string, error) {
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	notices := map[string]string{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && !hidden(n) {
			name := strings.TrimSpace(attr(n, "data-room-name"))
			if name != "" {
				if label := findClass(n, "room_left"); label != nil && !hidden(label) {
					text := strings.Join(strings.Fields(textContent(label)), " ")
					if text != "" {
						notices[normalize(name)] = text
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return notices, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}
func findClass(n *html.Node, class string) *html.Node {
	if n.Type == html.ElementNode && hasClass(n, class) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findClass(c, class); found != nil {
			return found
		}
	}
	return nil
}
func hasClass(n *html.Node, class string) bool {
	for _, item := range strings.Fields(attr(n, "class")) {
		if item == class {
			return true
		}
	}
	return false
}
func hidden(n *html.Node) bool {
	for current := n; current != nil; current = current.Parent {
		if current.Type != html.ElementNode {
			continue
		}
		style := strings.ToLower(strings.ReplaceAll(attr(current, "style"), " ", ""))
		if strings.Contains(style, "display:none") || hasAttr(current, "hidden") || strings.EqualFold(attr(current, "aria-hidden"), "true") || hasClass(current, "d-none") || hasClass(current, "hidden") {
			return true
		}
	}
	return false
}
func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
func parseBRL(value string) (int64, bool) {
	m := regexp.MustCompile(`R\$\s*([\d.]+),(\d{2})`).FindStringSubmatch(value)
	if len(m) == 0 {
		return 0, false
	}
	whole, err := strconv.ParseInt(strings.ReplaceAll(m[1], ".", ""), 10, 64)
	if err != nil {
		return 0, false
	}
	frac, _ := strconv.ParseInt(m[2], 10, 64)
	return whole*100 + frac, true
}
func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c")
	return strings.Join(strings.Fields(replacer.Replace(s)), " ")
}

func canonicalRoomName(s string) string {
	s = normalize(s)
	s = strings.NewReplacer("super luxo", "superluxo", "vista para o mar", "vista mar").Replace(s)
	if strings.Contains(s, "superluxo") {
		s = strings.ReplaceAll(s, "duplo", "")
	}
	ignored := map[string]bool{"quarto": true, "suite": true, "com": true, "e": true, "de": true, "do": true, "da": true, "para": true, "o": true, "a": true}
	fields := strings.Fields(s)
	kept := fields[:0]
	for _, field := range fields {
		if !ignored[field] {
			kept = append(kept, field)
		}
	}
	return strings.Join(kept, " ")
}

func roomPrice(prices map[string]int64, sourceKey string) (int64, bool) {
	wanted := canonicalRoomName(roomNames[sourceKey])
	for name, cents := range prices {
		if canonicalRoomName(name) == wanted && cents > 0 {
			return cents, true
		}
	}
	return 0, false
}

func Format(s Search, prices map[string]int64) string {
	return FormatWithAvailability(s, prices, nil)
}

func FormatWithAvailability(s Search, prices map[string]int64, availability map[string]string) string {
	return FormatCategories(s, CategoriesWithAvailability(s, prices, availability))
}

var safeAvailability = regexp.MustCompile(`(?i)^(?:restam? (?:apenas )?[0-9]{1,3} (?:quartos?|suítes?|unidades?)|últim[oa] (?:quarto|suíte|unidade))!?$`)

// FormatCategories rebuilds guest copy from typed rates.
func FormatCategories(s Search, categories []Category) string {
	allocation := hotelpolicy.Allocate(s.Ages)
	courtesy := allocation.Free
	paying := s.Adults + s.Children - courtesy
	configuration := map[int]string{1: "Solo", 2: "Duplo", 3: "Triplo", 4: "Quádruplo", 5: "Quíntuplo"}[paying]
	if courtesy == 1 {
		configuration += " + 01 cortesia infantil"
	} else if courtesy > 1 {
		configuration += fmt.Sprintf(" + %02d cortesias infantis", courtesy)
	}
	if allocation.Review {
		configuration = "Cortesias e camas extras sujeitas à conferência da equipe"
	} else if allocation.Extra > 0 {
		configuration += " (com cobrança de cama extra)"
	}
	lines := []string{}
	for _, category := range categories {
		line := fmt.Sprintf("• %s: %s", category.Name, formatBRL(category.TotalCents))
		if safeAvailability.MatchString(category.AvailabilityNotice) {
			line += "\n  ⚠️ " + category.AvailabilityNotice
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = []string{"Nenhuma suíte disponível foi localizada."}
	}
	nights := int(s.CheckOut.Sub(s.CheckIn).Hours() / 24)
	nightLabel := "noites"
	if nights == 1 {
		nightLabel = "noite"
	}
	return fmt.Sprintf("Período: %s a %s (%d %s)\nRegime: Café da manhã\nConfiguração: %s\n\nSuítes disponíveis\n%s\n\nOrçamento válido por 24 horas", s.CheckIn.Format("02/01/2006"), s.CheckOut.Format("02/01/2006"), nights, nightLabel, configuration, strings.Join(lines, "\n"))
}

func formatBRL(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("%sR$ %s,%02d", sign, whole, cents%100)
}

type Category struct {
	Key                string `json:"key"`
	SourceKey          string `json:"source_key"`
	Name               string `json:"name"`
	TotalCents         int64  `json:"total_cents"`
	AvailabilityNotice string `json:"availability_notice,omitempty"`
}

type Result struct {
	Text       string
	Categories []Category
}

// Categories selects the smallest available physical size in each commercial
// category that can hold the requested occupancy.
func Categories(s Search, prices map[string]int64) []Category {
	return CategoriesWithAvailability(s, prices, nil)
}

func CategoriesWithAvailability(s Search, prices map[string]int64, availability map[string]string) []Category {
	occupants := s.Adults + s.Children
	available := map[string]Category{}
	for rawName, cents := range prices {
		category, _, ok := classifyRoom(rawName)
		if !ok || cents <= 0 {
			continue
		}
		cents = (cents*int64(100-s.Discount) + 50) / 100
		category.TotalCents = cents
		category.AvailabilityNotice = strings.TrimSpace(availability[normalize(rawName)])
		if current, exists := available[category.SourceKey]; !exists || cents < current.TotalCents {
			available[category.SourceKey] = category
		}
	}
	result := []Category{}
	for _, slot := range commercialSlots(occupants) {
		for _, source := range slot.sources {
			if category, ok := available[source]; ok {
				category.Name = slot.name
				result = append(result, category)
				break
			}
		}
	}
	if occupants == 4 && len(result) == 0 {
		if category, ok := available["familia"]; ok {
			result = append(result, category)
		}
	}
	return result
}

type commercialSlot struct {
	name    string
	sources []string
}

func commercialSlots(occupants int) []commercialSlot {
	if occupants >= 5 {
		return []commercialSlot{{roomNames["familia"], []string{"familia"}}}
	}
	prefixes := []string{"duplo", "triplo", "quadruplo"}
	if occupants == 3 {
		prefixes = prefixes[1:]
	} else if occupants == 4 {
		prefixes = prefixes[2:]
	}
	sources := func(suffix string) []string {
		result := make([]string, len(prefixes))
		for i, prefix := range prefixes {
			result[i] = prefix + suffix
		}
		return result
	}
	result := []commercialSlot{
		{"Suíte Deluxe com vista para o mar", sources("Vista")},
		{"Suíte Deluxe com varanda", sources("Deluxe")},
		{"Suíte com varanda", sources("Varanda")},
		{"Suíte interna", sources("")},
	}
	if occupants <= 2 {
		result = append([]commercialSlot{{"Suíte Superluxo com varanda e vista mar", []string{"superluxo"}}}, result...)
	}
	return result
}

func classifyRoom(rawName string) (Category, int, bool) {
	name := canonicalRoomName(rawName)
	has := func(value string) bool { return strings.Contains(name, value) }
	capacity := 0
	switch {
	case has("familia"):
		capacity = 5
	case has("quadruplo"):
		capacity = 4
	case has("triplo"):
		capacity = 3
	case has("duplo") || has("superluxo"):
		capacity = 2
	default:
		return Category{}, 0, false
	}
	if capacity == 5 {
		return Category{Key: "familia", SourceKey: "familia", Name: "Suíte Família Deluxe com vista mar"}, capacity, true
	}
	if has("superluxo") {
		return Category{Key: "superluxo", SourceKey: "superluxo", Name: "Suíte Superluxo com varanda e vista mar"}, capacity, true
	}
	prefix := map[int]string{2: "Duplo", 3: "Triplo", 4: "Quádruplo"}[capacity]
	sourcePrefix := map[int]string{2: "duplo", 3: "triplo", 4: "quadruplo"}[capacity]
	switch {
	case has("deluxe") && has("vista mar"):
		return Category{Key: "deluxe_vista_mar", SourceKey: sourcePrefix + "Vista", Name: "Suíte " + prefix + " Deluxe com varanda e vista mar"}, capacity, true
	case has("deluxe"):
		return Category{Key: "deluxe_varanda", SourceKey: sourcePrefix + "Deluxe", Name: "Suíte " + prefix + " Deluxe com varanda"}, capacity, true
	case has("varanda"):
		return Category{Key: "varanda", SourceKey: sourcePrefix + "Varanda", Name: "Suíte " + prefix + " com varanda"}, capacity, true
	default:
		return Category{Key: "interna", SourceKey: sourcePrefix, Name: "Suíte " + prefix + " interna"}, capacity, true
	}
}

func ValidOffer(s Search, r Result) bool {
	occupants := s.Adults + s.Children
	if s.Discount != 0 || s.Adults < 1 || s.Children != len(s.Ages) || occupants > 5 || len(r.Categories) == 0 || hotelpolicy.Allocate(s.Ages).Review {
		return false
	}
	seen := map[string]bool{}
	for _, c := range r.Categories {
		expected, capacity, known := classifyRoom(roomNames[c.SourceKey])
		if c.AvailabilityNotice != "" && !safeAvailability.MatchString(c.AvailabilityNotice) {
			return false
		}
		if !known || expected.Key != c.Key || capacity < occupants || c.TotalCents <= 0 || seen[c.Key] || c.Name == "" || c.Key == "" {
			return false
		}
		seen[c.Key] = true
		valid := false
		for _, slot := range commercialSlots(occupants) {
			for _, src := range slot.sources {
				if src == c.SourceKey && slot.name == c.Name {
					valid = true
				}
			}
		}
		if occupants == 4 && c.SourceKey == "familia" && c.Key == "familia" && c.Name == expected.Name {
			valid = true
		}
		if !valid {
			return false
		}
	}
	return true
}
