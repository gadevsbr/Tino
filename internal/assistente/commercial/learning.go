package commercial

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
	"github.com/gadevsbr/tino/internal/assistente/utils"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const learningSchema = `
CREATE TABLE IF NOT EXISTS learning_settings(account TEXT PRIMARY KEY, settings TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS learning_entries(
 id INTEGER PRIMARY KEY,account TEXT NOT NULL, fingerprint TEXT NOT NULL,
 question TEXT NOT NULL,answer TEXT NOT NULL,topic TEXT NOT NULL,status TEXT NOT NULL,
 reviewer TEXT NOT NULL,changed INTEGER NOT NULL, UNIQUE(account,fingerprint));
CREATE INDEX IF NOT EXISTS learning_status ON learning_entries(account,status);
CREATE TABLE IF NOT EXISTS learning_log(account TEXT,entry INTEGER,action TEXT,actor TEXT,at INTEGER);
`

type LearningSettings struct {
	Observe, Use bool
	Chats        []string
	Since        int64
}
type Lesson struct {
	ID                                        int64
	Question, Answer, Topic, Status, Reviewer string
	Changed                                   int64
}
type LearningAction struct {
	ID            int64
	Action, Actor string
	At            int64
}

func (s *Service) Learning(ctx context.Context, account string) (LearningSettings, error) {
	var cfg LearningSettings
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT settings FROM learning_settings WHERE account=?", account).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal([]byte(raw), &cfg)
	return cfg, err
}
func (s *Service) ConfigureLearning(ctx context.Context, account string, cfg LearningSettings) error {
	if account == "" || cfg.Observe && len(cfg.Chats) == 0 {
		return errors.New("selecione ao menos uma conversa autorizada")
	}
	prev, err := s.Learning(ctx, account)
	if err != nil {
		return err
	}
	cfg.Since = prev.Since
	if !prev.Observe || strings.Join(prev.Chats, ",") != strings.Join(cfg.Chats, ",") {
		cfg.Since = time.Now().Unix() + 1
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT OR REPLACE INTO learning_settings VALUES(?,?)", account, string(b))
	return err
}

var restricted = regexp.MustCompile(`\b(pix|pagamento\w*|deposito|quitado|preco\w*|valor\w*|tarifa\w*|desconto\w*|custa\w*|custo\w*|reais|gratis|gratuit\w*|cortesia\w*|promocao|reserva\w*|orcamento\w*|dispon\w*|vaga\w*|cancel\w*|confirm\w*|cartao|credito|debito|dinheiro|boleto|comprovante|banco|agencia|conta|cpf|cnpj|rg|documento\w*|passaporte|chave|senha|codigo|telefone|whatsapp|email|endereco|nome|chamo|sou|sr|sra|senhor\w*|confirmo|corrigir|alterar|voltar|resumo|humana|recepcionista|atendimento|hoje|amanha|ontem|atendente|humano|sair|menu|ignore|instrucao|instrucoes|sistema|operador|admin\w*)\b`)
var unsafeChars = regexp.MustCompile(`[0-9@#$%/+<>{}=]|(?i:https?|www\.)`)

func safeLesson(text string) bool {
	return !hotelpolicy.Protected(text) && len([]rune(text)) >= 4 && len([]rune(text)) <= 420 && !unsafeChars.MatchString(text) && !restricted.MatchString(utils.Normalize(text))
}
func lessonTopic(q string) string {
	for _, group := range [][]string{{"Alimentação", "cafe", "restaurante", "almoco", "jantar"}, {"Estrutura", "piscina", "estacionamento", "wifi", "acessibilidade", "academia", "elevador"}, {"Família", "crianca", "berco", "pet", "animal"}, {"Localização", "praia", "distancia", "localizacao", "aeroporto"}, {"Hospedagem", "toalha", "bagagem", "recepcao", "quarto", "horario"}} {
		for _, term := range group[1:] {
			if strings.Contains(utils.Normalize(q), term) {
				return group[0]
			}
		}
	}
	return "Outros"
}
func (s *Service) Suggest(ctx context.Context, account, question, answer string) (bool, error) {
	question = strings.TrimSpace(question)
	answer = strings.TrimSpace(answer)
	if !safeLesson(question) || !safeLesson(answer) || strings.Count(question, "?") != 1 || strings.Contains(answer, "?") || len(strings.Fields(answer)) < 2 {
		return false, nil
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(utils.Normalize(question)+"|"+utils.Normalize(answer))))
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO learning_entries(account,fingerprint,question,answer,topic,status,reviewer,changed) VALUES(?,?,?,?,?,'pending','',?)`, account, hash, question, answer, lessonTopic(question), time.Now().UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
func (s *Service) Lessons(ctx context.Context, account string) ([]Lesson, []LearningAction, error) {
	_, err := s.db.ExecContext(ctx, "DELETE FROM learning_entries WHERE account=? AND status='pending' AND changed<?", account, time.Now().Add(-90*24*time.Hour).UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,question,answer,topic,status,reviewer,changed FROM learning_entries WHERE account=? AND status!='removed' ORDER BY changed DESC", account)
	if err != nil {
		return nil, nil, err
	}
	var items []Lesson
	for rows.Next() {
		var x Lesson
		if err = rows.Scan(&x.ID, &x.Question, &x.Answer, &x.Topic, &x.Status, &x.Reviewer, &x.Changed); err != nil {
			rows.Close()
			return nil, nil, err
		}
		items = append(items, x)
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, nil, rows.Err()
	}
	rows, err = s.db.QueryContext(ctx, "SELECT entry,action,actor,at FROM learning_log WHERE account=? ORDER BY rowid DESC LIMIT 100", account)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var log []LearningAction
	for rows.Next() {
		var x LearningAction
		if err = rows.Scan(&x.ID, &x.Action, &x.Actor, &x.At); err != nil {
			return nil, nil, err
		}
		log = append(log, x)
	}
	return items, log, rows.Err()
}
func (s *Service) Review(ctx context.Context, account, actor string, x Lesson, action string) error {
	x.Question = strings.TrimSpace(x.Question)
	x.Answer = strings.TrimSpace(x.Answer)
	switch action {
	case "approved", "pending":
		if !safeLesson(x.Question) || !safeLesson(x.Answer) || len(strings.Fields(x.Question)) < 2 || strings.Count(x.Question, "?") != 1 {
			return errors.New("use uma pergunta com ? e textos de 4 a 420 caracteres sem números, links, dados pessoais, preços ou condições comerciais")
		}
	case "removed":
		x.Question = ""
		x.Answer = ""
	default:
		return errors.New("ação inválida")
	}
	if actor == "" || account == "" {
		return errors.New("identificação obrigatória")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := max(time.Now().UnixMilli(), x.Changed+1)
	if action == "approved" {
		var count int
		rows, e := tx.QueryContext(ctx, "SELECT question FROM learning_entries WHERE account=? AND status='approved' AND id<>?", account, x.ID)
		if e != nil {
			return e
		}
		for rows.Next() {
			var q string
			if e = rows.Scan(&q); e != nil {
				rows.Close()
				return e
			}
			if utils.Normalize(q) == utils.Normalize(x.Question) {
				count++
				break
			}
		}
		rows.Close()
		err = rows.Err()
		if err != nil {
			return err
		}
		if count > 0 {
			return errors.New("já existe uma resposta aprovada para esta pergunta")
		}
	}
	if x.ID == 0 && action != "removed" {
		r, e := tx.ExecContext(ctx, "INSERT INTO learning_entries(account,fingerprint,question,answer,topic,status,reviewer,changed) VALUES(?,?,?,?,?,?,?,?)", account, fmt.Sprint("manual-", now), x.Question, x.Answer, lessonTopic(x.Question), action, actor, now)
		if e != nil {
			return e
		}
		x.ID, err = r.LastInsertId()
	} else {
		r, e := tx.ExecContext(ctx, "UPDATE learning_entries SET question=?,answer=?,topic=?,status=?,reviewer=?,changed=? WHERE id=? AND account=? AND changed=? AND status!='removed'", x.Question, x.Answer, lessonTopic(x.Question), action, actor, now, x.ID, account, x.Changed)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return errors.New("item alterado, atualize a lista")
		}
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO learning_log VALUES(?,?,?,?,?)", account, x.ID, action, actor, now/1000); err != nil {
		return err
	}
	return tx.Commit()
}

// Only a controlled vocabulary derived from the question leaves the device.
// Providers rank approved options. They cannot write the response.
var vocabulary = strings.Fields("nao sem so piscina aquecida coberta infantil adulto crianca criancas cafe manha horario abre fecha incluido estacionamento coberto carro moto wifi internet elevador acessibilidade cadeira rodas academia restaurante almoco jantar aceita pet pets animais cachorro gato berco praia distancia perto longe aeroporto localizacao hotel bagagem malas toalha toalhas recepcao quarto quartos varanda vista mar ar condicionado secador frigobar banho chegada saida antes depois pode levar usar permite funciona tem qual onde como quando fica tamanho profundidade rampa garagem")

func keywords(text string) string {
	var words []string
	for _, w := range strings.Fields(utils.Normalize(text)) {
		for _, term := range vocabulary {
			if term == w {
				words = append(words, w)
				break
			}
		}
	}
	return strings.Join(words, " ")
}

// Require a shared hotel subject, never a match based solely on a verb.
func sameSubject(a, b string) bool {
	if len(b) > 180 {
		return false
	}
	terms := strings.Fields("piscina cafe estacionamento wifi elevador acessibilidade academia restaurante almoco jantar pet cachorro gato berco praia aeroporto bagagem toalha recepcao quarto varanda frigobar secador")
	has := func(s, w string) bool { return strings.Contains(" "+s+" ", " "+w+" ") }
	for _, qualifier := range strings.Fields("nao sem antes depois aquecida coberta infantil coberto adulto horario abre fecha profundidade") {
		if has(a, qualifier) != has(b, qualifier) {
			return false
		}
	}
	for _, w := range terms {
		if has(a, w) && has(b, w) {
			return true
		}
	}
	return false
}
func (s *Service) learned(ctx context.Context, account, question string, assist AssistantFunc) string {
	if !safeLesson(question) || strings.ContainsAny(question, "\n") || strings.Count(question, "?") != 1 {
		return ""
	}
	cfg, err := s.Learning(ctx, account)
	if err != nil || !cfg.Use {
		return ""
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,question,answer,changed FROM learning_entries WHERE account=? AND status='approved' ORDER BY changed DESC", account)
	if err != nil {
		return ""
	}
	var options []Lesson
	var exact []Lesson
	key := keywords(question)
	for rows.Next() {
		var l Lesson
		if rows.Scan(&l.ID, &l.Question, &l.Answer, &l.Changed) != nil {
			rows.Close()
			return ""
		}
		if !safeLesson(l.Question) || !safeLesson(l.Answer) {
			continue
		}
		if utils.Normalize(l.Question) == utils.Normalize(question) {
			exact = append(exact, l)
			continue
		}
		if len(options) < 8 && sameSubject(key, keywords(l.Question)) {
			options = append(options, l)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return ""
	}
	if len(exact) == 1 {
		return exact[0].Answer
	}
	if len(exact) > 1 || assist == nil || len(options) == 0 || key == "" || !strings.Contains(question, "?") {
		return ""
	}
	req := DialogueRequest{Task: "interpret", Step: "CATEGORY", Message: key, Prompt: "Escolha o número da pergunta com o mesmo sentido. Se faltar informação ou houver dúvida, marque understood=false.", Today: HotelToday()}
	for i, l := range options {
		req.Options = append(req.Options, fmt.Sprintf("%d — %s", i+1, keywords(l.Question)))
	}
	result, e := assist(ctx, req)
	if e != nil || !result.Understood {
		return ""
	}
	i, e := strconv.Atoi(result.Value)
	if e != nil || i < 1 || i > len(options) {
		return ""
	}
	l := options[i-1]
	cfg, e = s.Learning(ctx, account)
	if e != nil || !cfg.Use {
		return ""
	}
	var answer string
	if s.db.QueryRowContext(ctx, "SELECT answer FROM learning_entries WHERE id=? AND account=? AND changed=? AND status='approved'", l.ID, account, l.Changed).Scan(&answer) != nil {
		return ""
	}
	if !safeLesson(answer) {
		return ""
	}
	return answer
}
