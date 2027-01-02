# Estado

## Etapa 130 - Orçamentos por quarto v0.32.14

- Distribuição de famílias, consulta por ocupação para grupos e preferências após a cotação. Regressões em internal/assistente/app/replay_test.go com motor simulado.

## Etapa 129 - Despesas sempre em dinheiro v0.32.13

- Despesa do Bitz é retirada em dinheiro, sem exceção por método, debitando o caixa final da folha (sem data já caíam na última folha).

## Etapa 127 - Config comercial mesclada e salva nas duas contas v0.31.2

- Linha vazia na Comercial bloqueava o fallback. Configuration mescla campos vazios da outra conta; SaveCommercialConfig grava em todas as contas conectadas.

## Etapa 126 - Config comercial vale pras duas contas v0.31.1

- Desktop salvava config na conta Operacao; atendimento (teste e comercial) lia a Comercial e pegava mensagens vazias. Configuration cai pra config salva existente.

## Etapa 125 - Ordem das mensagens do orçamento v0.31.0

- Orçamento -> produtos do catálogo -> Mensagem final 1 e 2 -> escolha da categoria -> Mensagem 3 (pagamento/dados) -> comprovante pro validador -> Mensagem 4 na aprovação. Final1/2 saíram de Messages pra AfterCatalog nos dois caminhos; seleção sem plano também manda Mensagem 3 em vez de handoff.

## Etapa 124 - Aba Catálogo lista todas as contas v0.30.3

- ListCatalog consultava só a conta Operação; produto configurado na Comercial não aparecia. ListAll + conta no card + remoção por conta/categoria.

## Etapa 123 - Confirmar proprietário do catálogo v0.30.2

- "confirmar proprietario" era capturado pelo comando de confirmação de pagamento (prefixo confirmar) e morria em sql no rows. Excluído do paymentConfirmationCommand.

## Etapa 122 - Catálogo com LID v0.30.1

- NormalizeAccount aceita HiddenUserServer (LID): produto do catálogo Business chegava com proprietário @lid e era recusado.

## Etapa 121 - Áudio, resumo de handoff e funil v0.30.0

- Áudio do hóspede transcrito via Groq Whisper (mesma chave) e tratado como texto; falha mantém handoff.
- Aviso de handoff leva resumo (orçamento, categorias, onde travou, última mensagem).
- Comando de operador funil: contatos por etapa do atendimento.

## Etapa 120 - Pré-reserva por requisição direta v0.29.0

- Mapeado do HAR do Mateus (30/12): get_pessoa_by_documento -> get_quartos_reserva -> disponibilidade-uh -> verifica-quarto -> POST save com o modelo vueReserva. Wizard de cliques vira fallback (só se falhar antes de salvar; save nunca repete).

## Etapa 119 - Pacotes no orçamento por link v0.28.2

- Orçamento de operador via link OmniBees também recebe *PACOTE REVEILLON/START* e segunda confirmação abaixo do mínimo.

## Etapa 118 - D1: hash sem saúde v0.28.1

- Saúde (timestamps) fora do hash do snapshot: painel não apaga/reinsere contatos+fila a cada sync. Heartbeat do Worker 5 min.

## Etapa 117 - Pacotes Reveillon/Start v0.28.0

- Check-in 30/12 ou 31/12: *PACOTE REVEILLON* no orçamento, mínimo 04 diárias com segunda confirmação se menor. Fins de semana de janeiro (sex/sáb/dom): *PACOTE START*, mínimo 02. Vale p/ hóspede e operador.

## Etapa 116 - Orçamento único também p/ operador v0.27.1

- Comando único de orçamento funciona no chat de operador (sessão guiada alimentada de uma vez), não só no atendimento ao hóspede.

## Etapa 115 - Orçamento em comando único v0.27.0

- "orçamento 2 adultos 1 criança 09 anos 30/12/2026 a 04/01/2027" entra direto no fluxo com todos os campos lidos (datas, quartos, adultos, crianças, idades), sem menu nem perguntas repetidas.

## Etapa 114 - /caixa salva no analítico v0.26.2

- /caixa grava cada dia no analítico de caixa (actor bitz-caixa, substitui só o que ele mesmo importou; dia fechado não mexe) e avisa quantos dias salvou.

## Etapa 113 - /caixa por dia detalhado v0.26.1

- /caixa gera um PDF por dia (DD-MM-AAAA.pdf), movimento a movimento por método, abertura encadeada dia a dia; despesas sem data na última folha.

## Etapa 112 - Comando /caixa v0.26.0

- /caixa no WhatsApp: primeira vez pede o link confcaixa e guarda o id; puxa GET /sistema/relatorio/caixas/<id>/A, gera folha do caixa inteiro (abertura, dinheiro/cartão/pix/depósito, despesas) e manda o PDF.

## Etapa 111 - Mensagens do /att claras v0.25.1

- /att agrupado (Liberaram / Nova entrada hoje / Outras mudanças), antes → depois por quarto, total e desde quando.

## Etapa 110 - Comando /att v0.25.0

- WhatsApp /att: lê Bitz, compara com att-scenario.json (só desse comando), avisa liberados/novas entradas/mudanças no chat e no grupo das camareiras; primeira vez só salva o cenário.

## Etapa 109 - Leitura direta desembrulhada v0.24.4

- HAR do Mateus (27/12): situacao_suites responde {dados:{suites:[...]}}; robô não desembrulhava e caía na raspagem. Corrigido + R/reservado vira checkin. Semântica: checkout=saída hoje, checkin=entrada seguinte hoje.

## Etapa 108 - Troca do dia corrigida v0.24.3

- checkin do Bitz olha a reserva seguinte; saída derivada de data_final=hoje. Fila ganha kind saida-entrada (prioridade máxima, rosa "Sai e entra hoje" no painel).

## Etapa 107 - Saída e entrada no PDF v0.24.2

- Leitura direta expõe checkin/checkout do dia; ocupado com saída+entrada vira SAIDA_ENTRADA (rosa), só saída vira SAIDA, check-in com saída idem. Teste TestPanelStatusSameDayTurnover.

## Etapa 106 - Bitz por requisição direta v0.24.1

- Mapa capturado pelo Mateus no Network: GET /hotel/painel/uh/situacao_suites e POST /sistema/quarto/quarto/setstatus data={"id","status"} (D disponibiliza, M interditado, L ocupado).
- Robô lê e libera por chamada direta dentro da sessão; clique fa-unlock e grupo são fallbacks. Correção: edição anterior tinha comido o def release_room.


## Etapa 105 - Painel camareira novo + consumação v0.24.0

- Cards nas cores da legenda do PDF (Entrada amarelo, Limpar roxo, cinza interditado, Pronto verde), troca Para limpar/Prontos, PWA instalável.
- Consumação do frigobar marcada ao concluir vai na mensagem do grupo (mesmo quando libera automático).


## Etapa 104 - Automática principal + grupo fallback v0.23.1

- Causa do browser_or_timeout no login: teto de 60s do DynamicFetcher matava o login paciente. Teto subiu pra 240s.
- Marcou limpo: tenta liberar no Bitz; se falhar, avisa no grupo das camareiras.


## Etapa 103 - Aviso no grupo das camareiras v0.23.0

- Decisão do Mateus (25/12/2026): parar de liberar no Bitz pelo robô. Marcou limpo, o bot avisa no grupo das camareiras (grupo escolhido em Integração Bitz > Camareiras) e a recepção libera no Bitz.


## Etapa 102 - Liberação por classe v0.22.9

- Fluxo exato do Mateus: clicar no quarto > .fa-unlock > .swal2-confirm (SIM), esperar 3s, repetir fa-unlock + SIM.


## Etapa 101 - Login Bitz paciente v0.22.8

- Login do robô espera mais e traz o texto da tela no erro. Retry de liberação deduplicado na nuvem.


## Etapa 100 - Relatório de quartos reflete o Bitz v0.22.7

- Mapa local (fonte do PDF "enviar relatorio") agora mapeia cinza SUJO e bandeira SUJO como Limpar, manutenção como Interditado. Gerar o relatório (WhatsApp e desktop) força leitura nova do painel UH antes.


## Etapa 99 - Correção da liberação + retry v0.22.6

- Busca do botão Disponibilizar mais tolerante (clique no cartão e ancestrais, texto parcial, visibilidade por retângulo) e erro traz os rótulos visíveis. Botão "Tentar liberar de novo" no painel quando a liberação falha.


## Etapa 98 - Fatia 3: limpo libera no Bitz v0.22.5

- Marcar limpo no painel das camareiras libera o quarto no Bitz: cinza SUJO pelo Disponibilizar individual, bandeira SUJO pela aba Limpar e Disponibilizar em massa, com releitura de conferência. Cinza de manutenção nunca é tocado. Resultado (liberado/falha) aparece na fila.


## Etapa 97 - Atualizar cenário pelas camareiras v0.22.4

- Botão "Atualizar cenário" no painel das camareiras força a leitura do painel UH do Bitz pelo desktop (comando panel_refresh), sem esperar o ciclo de 30 minutos.


## Etapa 96 - Reset da governança v0.22.3

- Botão no painel admin limpa fila e histórico de governança na nuvem e manda o desktop apagar o histórico local (comando governance_reset), para testar do zero. Camareiras cadastradas são mantidas.


## Etapa 95 - Entradas do dia na fila das camareiras v0.22.2

- Quartos com check-in no dia entram na fila de governança com prioridade máxima (Entrada hoje), antes de Limpeza e cinza SUJO. Cadastro das camareiras migrou para o painel admin web (nome+PIN), sem depender da sincronização do desktop.


## Etapa 94 - Aviso de painel desconectado na Governança v0.22.1

- Primeira tentativa de login de camareira recusada porque o desktop não sincronizava com o painel web desde 09/12. A seção Governança agora mostra o estado da conexão e onde conectar.


## Etapa 93 - Painel das camareiras v0.22.0 (governança, fatia 2)

- Camareiras com login individual (nome+PIN) gerenciadas na Integração Bitz; fila geral derivada do painel UH (Limpeza primeiro, depois cinza SUJO), assumir/marcar limpo pelo painel web, com quem fez e horários registrados no desktop.
- Sincronização pela ponte existente: fila e credenciais (hash do PIN) sobem no snapshot, ações descem como comandos room_assume/room_done. Marcar limpo ainda não escreve no Bitz (fatia 3).


## Etapa 92 - Justificativa dos interditados v0.21.5

- Status pela cor validado em uso: 20 interditados exatamente os do painel. Justificativa ainda não lida; busca ampliada para atributos do card, descendentes e ancestrais.


## Etapa 91 - Status do painel pela cor do card v0.21.4

- Diagnóstico real: card sem glifo no texto (40 desconhecidos, 2 check-in). Status passa a ser detectado pela cor de fundo do card (verde/cinza/laranja/vermelho/azul-marinho), com a cor no diagnóstico.


## Etapa 90 - Diagnóstico da leitura do painel v0.21.3

- Primeira leitura real: contadores tortos e status não reconhecidos. Contadores corrigidos (rótulo do irmão), status também pela classe do ícone Font Awesome, e a tela mostra contagem por status + texto cru de um card para diagnóstico.


## Etapa 89 - Modo rooms aceito pelo robô v0.21.2

- A validação de modos do runner rejeitava o modo novo de leitura (invalid_mode); teste de acesso seguia válido por usar o modo login. Corrigido.


## Etapa 88 - Feedback da leitura do painel v0.21.1

- Botão "Ler painel agora" mostra "Lendo painel..." girando durante a leitura (30-60s) e o erro aparece na própria seção, sem depender do aviso passageiro.


## Etapa 87 - Leitura do painel UH do Bitz v0.21.0 (governança, fatia 1)

- Robô Bitz ganha modo somente leitura do painel UH: status pelo ícone do card, faixa SUJO, contadores e observação/manutenção dos interditados.
- Sincronização a cada 30 min (6h-23h) com a integração ativa + botão "Ler painel agora" na Integração Bitz; fotografia diária das 16h guardada (cinza-sujo aguardando camareira, sem liberação automática).
- Mapa de quartos do Tino reflete o painel (fonte da verdade), com histórico auditado. Nada é escrito no Bitz nesta fatia.


## Etapa 86 - Recusa de permissão só para comando reconhecido v0.20.2

- Operador conversando normalmente no Comercial recebia a recusa de permissão de comandos. Agora a recusa só aparece quando o texto é um comando interno reconhecido (ou mídia financeira); conversa normal fica em silêncio.


## Etapa 85 - Conta padrão da home v0.20.1

- Na tela Contas do WhatsApp, escolha de qual conta as conversas aparecem ao abrir a home (Conversas): Automático (Comercial pareada, senão Operação), Comercial ou Operação. Preferência persistida no registro de contas, com auditoria; o seletor da tela de Conversas continua trocando na hora.


## Etapa 84 - Dois WhatsApps, fatias 2+3: roteamento por permissão e UI v0.20.0

- Um serviço do assistente por conta sobre o mesmo banco operacional; permissões lidas ao vivo do registro a cada mensagem, toggle na UI vale na hora.
- Comercial: atendimento, orçamento (produtos), criar pré-reserva e aprovação. Operação: comandos, financeiro, alertas internos; desconhecido recebe silêncio e aprovação nela é só cópia informativa (responder na cópia não aprova; a solicitação chega nas duas contas). Operador pedindo na conta errada recebe recusa nomeando a conta.
- Scheduler (alertas, resumo, backup) roda uma vez, na Operação. Histórico de conversas separado por conta com seletor Comercial/Operação; envio manual sai pela conta selecionada.
- UI: toggles de permissão editáveis nos cartões das contas e lista de auditoria das mudanças.
- Falta a fatia 4: validação real com o número comercial pareado, fluxo cruzado ponta a ponta.


## Etapa 83 - Botão Buscar atualização v0.19.2

- A checagem automática só rodava na abertura; com o Tino aberto desde antes da release, ele nunca procurava atualização. Agora checa na abertura e a cada 6 horas, e há botão "Buscar atualização" no rodapé da barra lateral, que sempre responde o resultado (já está na mais recente, baixando/instalando ou o erro).
- Download verificado ao vivo contra o GitHub a partir da v0.18.16: baixa a release Latest e valida o SHA-256.


## Etapa 82 - Dois WhatsApps, fatia 1: contas e sessões v0.19.1

- Desenho aprovado em 23/12/2026: Comercial só atendimento, Operação todo o resto, mesmo banco operacional compartilhado, permissões por conta na UI. Decisões: sessão atual migra para a Operação, desconhecido na Operação recebe silêncio, aprovação continua no Comercial e a Operação recebe só cópia informativa da solicitação.
- Fatia 1 entregue: `internal/accounts` (registro persistido em `whatsapp-accounts.json`, presets de permissão, auditoria de mudanças, mesmo número nas duas contas recusado), dois `session.Manager` com arquivos isolados (`sessions/comercial.db`, `sessions/operacao.db`), migração automática da sessão legada para a Operação sem reparear, status/QR/conectar/resetar/ligar-desligar por conta no backend e cartões das contas em Central de recursos > Contas do WhatsApp.
- Comportamento atual preservado: Operação é a conta principal do motor hoteleiro; Comercial nasce desligada, só conecta quando o operador pede e ainda não processa mensagens. Roteamento por permissão, `account_id` nas origens e toggles de permissão na UI são as fatias 2 e 3.
- Testes: `internal/accounts`, `internal/session` (migração) e `cmd/tino-modern` verdes; frontend compila.
- A v0.19.0 saiu sem o código da fatia (o envio subiu só o registro); republicada como v0.19.1 com o código conferido arquivo por arquivo na branch e no executável.

## Etapa 81 - Cliente WhatsApp desatualizado v0.18.16

- Evidencia real: na v0.18.15 o pareamento foi recusado e a mensagem nova nomeou a causa, `err-client-outdated` (405). O whatsmeow estava em versao de 25/09/2026.
- Correcao: whatsmeow atualizado para 21/12/2026 e `refreshWAVersion` em `internal/session/manager.go` busca a versao atual do WhatsApp Web antes de cada conexao, adotando-a quando mais nova que a embutida; falha na busca mantem a versao embutida. Isso evita o 405 voltar quando a biblioteca envelhecer.
- Release v0.18.16 publicada em 21/12/2026 pelo workflow de release: https://github.com/gadevsbr/Tino/releases/tag/v0.18.16, commit `e90b08e`, Latest, assets `Tino.exe`, `tino-cli-windows-amd64.exe` e `Tino.exe.sha256`. SHA-256 do `Tino.exe` conferido apos download: `EFCAEB9FC492499745983D915A8B33EBB6AB75C8888BA63619674A277A6D255C`.
- Pendente: validar o pareamento real na v0.18.16.

## Etapa 80 - Causa do erro de pareamento QR v0.18.15

- Diagnostico: `ConnectWithQR` so tratava `code`, `success` e `timeout`; eventos finais do whatsmeow sem erro anexado (`err-unexpected-state`, `err-client-outdated`, `err-scanned-without-multidevice`) eram engolidos e viravam apenas "canal QR encerrado antes da autenticacao", sem a causa.
- Correcao: cada evento final vira erro proprio com o proximo passo (gerar novo QR, atualizar o Tino ou ativar multidispositivo), passkey continua nao-final, evento desconhecido e nomeado, canal fechado apos autenticacao retorna sucesso e pareamento duplicado e travado por mutex. Testes de regressao em `internal/session/manager_test.go`.
- Release v0.18.15 publicada em 21/12/2026 pelo novo workflow `.github/workflows/release.yml` (GitHub Actions, windows-latest, script oficial `scripts/build.ps1`): https://github.com/gadevsbr/Tino/releases/tag/v0.18.15, commit `adaed8b`, assets `Tino.exe`, `tino-cli-windows-amd64.exe` e `Tino.exe.sha256`, marcada Latest para o auto-update. SHA-256 do `Tino.exe` conferido apos download: `F467F4B2E0B47D67F220A1832E0AEDAB4D8DF02FE776A55AF7F7F1DCB5D90DD0`.
- Versoes alinhadas em 0.18.15 (`package.json`, `wails.json`, README). Nao validado ainda em uso real: se o pareamento falhar de novo, a mensagem nova diz a causa; registrar aqui qual evento apareceu.

## Etapa 79 - Groq e Cloudflare cooperativos v0.18.4

- O provedor Groq voltou ao atendimento atual sem substituir a IA Cloudflare. Cloudflare prioriza interpretacao estruturada e Groq assume quando ela falha; Groq prioriza redacao natural e Cloudflare funciona como fallback.
- Ambos passam pelos validadores locais: nenhuma IA define preco, disponibilidade, termos, pagamento, confirmacao ou aprovacao. Telefone e e-mail sao minimizados antes do Groq.
- A tela `Central de recursos > Inteligencia Artificial` agora exibe configuracoes separadas para Cloudflare e Groq. A configuracao DPAPI anterior em `data/operations/guest-ai-config.json` foi reutilizada; chave armazenada e Groq ativo foram confirmados sem revelar o segredo.
- Evidencia: suite Go completa, go vet, testes Node e build Wails `v0.18.4` passaram. SHA-256: `E61CFD3B5ABFFA881A4799F9D9E1167D91B3AD94410359929EE695AF61065604`.

## Etapa 78 - Recuperacao da raiz de dados existente v0.18.3

- Diagnostico: a instalacao recente usava `C:/tino/data`, enquanto a branch nova abriu uma base diferente em `%APPDATA%/Tino/data`; nenhum dado havia sido apagado.
- O desktop agora detecta a configuracao na pasta pai do executavel e reutiliza uma raiz legada somente quando encontra marcadores reais de dados. Instalacoes novas continuam usando o diretorio persistente do usuario.
- Backup recuperavel criado em `C:/tino/recovery-backups/data-root-20261206-130735` antes da migracao.
- Evidencia real: ao abrir `v0.18.3`, `C:/tino/data/operations/hotel.db` migrou de 28 para 33 tabelas e preservou 1 configuracao comercial, 2 atendimentos e 2 pre-reservas. SHA-256: `EA55098F79DB04B56F58CBE821AF6666ECF40C68C1886969374FC706F266E860`.

## Etapa 77 - Confirmacao financeira antes da pre-reserva v0.18.2

- O comprovante e enviado primeiro ao financeiro com valor total, sinal minimo de 50% e comando auditavel `confirmar pagamento CODIGO`.
- O Bitz somente e acionado depois da confirmacao financeira. Se a automacao falhar, nenhuma mensagem de erro e enviada ao hospede; todos os operadores recebem periodo, contato, quartos, categorias, ocupacao, valores e instrucao para concluir manualmente.
- Os dados selecionados permanecem persistidos entre o recebimento do comprovante e a confirmacao, e uma confirmacao duplicada e rejeitada.
- Evidencia: suite Go completa, testes Node do desktop, painel e Workers, build do painel web, runtime Scrapling empacotado em Python 3.14 e build Wails passaram. Build local `v0.18.2`, SHA-256 `94A926B9F0FA56875E6F100DE143DD41A5EBB9015935471898C1AC23462D60E0`.

## Etapa 53 — Mensagens indisponíveis na UI v0.15.16

- Pedido explícito: exibir falha de carregamento mesmo com sincronização bem-sucedida.
- Implementação: após autenticação, Conversas exibe “Não foi possível carregar as mensagens”. O workspace não é montado, sem lista, prévias, histórico ou compositor; bot, sessão e persistência continuam no backend.
- Evidência: testes Node existentes, builds frontend/Wails/CLI passaram; bundle compilado contém o texto solicitado. Workspace sem montagem impede prévias/histórico/compositor, sem mudanças no backend. Não afirmar inspeção visual automatizada.
- Instalado v0.15.16 e processo responsivo; WebView2 iniciado. Logs deste reinício não confirmaram autenticação WhatsApp, portanto não afirmar reconexão ou mensagem real validada. É apresentação simulada, sem controle de acesso por PIN.
- Release v0.15.16 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.16, commit `67ce2f4`, hashes dos assets conferidos. SHA-256 Tino.exe: `92798F4009BEB73CD6F3F53C7083C89F58F291E54AF868A63F72A32C9C044C39`.

## Etapa 52 — Grupos restritos a relatórios v0.15.15

- Pedido: respostas privadas; em grupos, somente relatórios de quartos e caixa.
- Implementação: filtro antes da fila e bloqueio central de saída; somente construtores de relatórios de quartos/caixa liberam envio ao grupo. Compartilhamento de vales e texto manual da UI recusados; grupos sem caixa ficam em silêncio.
- Evidência: testes de transporte/desktop, go vet e builds Wails/CLI passaram. Comandos gerais em grupo são ignorados antes de reivindicar a mensagem; testes cobrem saída bloqueada, relatórios permitidos e respostas privadas preservadas.
- Instalado v0.15.15, processo responsivo e logs confirmam autenticação/conexão com a mesma sessão. SHA-256 Tino.exe: `0399C06613C594C807313989963FEA967D60F36D539FFC47351ED0ACF7D6C65E`.
- Release v0.15.15 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.15, commit `7399468`, assets UI/CLI com hashes conferidos.
- Pendente: verificação pelo usuário em grupo real. Nenhuma mensagem de teste real enviada. Agendamento privado preexistente registrou falha de consulta LID para destinos cadastrados; não confundir com falha do bloqueio de grupos.

## Etapa 51 — Boletos a pagar e lembretes v0.15.14

- Pedido: lembrar boletos a pagar; usuário solicitou conclusão sem definir cadastro, destino ou horário.
- Escopo: cadastro manual na UI e comando WhatsApp, lista de pendentes/pagos/cancelados, baixa sem movimentar caixa, configuração nativa de destino/antecedência/horário. Sugestão: 3 dias antes às 9h BRT; envio desativado até o operador salvar um destino.
- Agendamento local: um aviso diário por boleto desde a antecedência até a baixa/cancelamento, incluindo atrasados. Retoma tentativas após falha; registro diário persiste no banco. Tino aberto e WhatsApp autenticado são necessários.
- Evidência: suíte Go completa, go vet, testes Node e build Wails/CLI passaram. Testes cobrem retomada após falha, ausência de duplicata diária após reinício, fuso/horário, interrupção após pagamento, cadastro por comando e API desktop com banco temporário. Bindings Wails das quatro ações conferidos.
- Inspeção visual: controle de UI não expôs apps/navegadores nesta sessão; build frontend passou, sem afirmar inspeção pixel a pixel.
- Instalado v0.15.14; backup SQLite consistente antes da migração. Banco real tem as duas tabelas novas, 42 quartos preservados e zero boletos de teste. Processo responsivo e logs de autenticação/conexão confirmados, mesma sessão.
- SHA-256 Tino.exe: `692C9981BFEDAB2C051C316D1A9D9F0034576D07BD18C08C5B9BE780C018C74D`.
- Release v0.15.14 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.14, commit funcional `37ff33f`, UI/CLI com hashes dos assets conferidos.
- Pendente: lembrete real após operador escolher destino. Nenhum lembrete real foi enviado.

## Etapa 50 — Números de entrada e saída na mensagem do relatório v0.15.13

- Pedido: incluir números dos quartos na mensagem que acompanha `relatorio em pdf`.
- Implementação: listas separadas de entrada (amarelo), saída (magenta) e saída e entrada (rosa); listas de sujos/desforrados preservadas. Situações vazias indicam “Nenhum quarto”.
- Evidência: testes de relatórios e transporte WhatsApp passaram, incluindo três status e listas vazias; go vet dos pacotes passou. Build Wails/CLI v0.15.13 concluído e instalado.
- Aplicativo reaberto responsivo; logs confirmam autenticação e conexão com a mesma sessão WhatsApp. SHA-256 Tino.exe: `92DDD7D59F2FDD48D3BC8B562D2D361FFC0A5A4D1514A235244A6452D2DFE1FC`.
- Release v0.15.13 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.13, commit `140044d`, UI e CLI com hashes conferidos.
- Pendente: recebimento real da mensagem pelo usuário. Nenhum envio real feito para validação.

## Etapa 49 — IA no fluxo comercial v0.15.12

- Implementação: interpretação de frases por etapa, perguntas naturais, suíte por nome, teste nativo e contador de chamadas. Preços, categorias, aprovação e pausa humana permanecem validados localmente. Placeholders literais “mensagem 1/2” não são enviados.
- Evidência real: para 01 → 1; casal → 2; nenhuma criança → 0; três anos → 3. Jornada com modelo real e banco temporário chegou ao pedido local de pré-reserva, preservando tarifa sintética e ocupação; sem chamar WhatsApp/Bitz.
- Ajustes após teste: schema de números, linguagem sem parentesco presumido e bloqueio de pedir datas novamente ao preparar pré-reserva.
- Validação: suíte Go completa, go vet, testes Node do frontend/Worker e build Wails/CLI passaram. Jornada com IA real repetida após os ajustes passou até a escolha Deluxe por nome; não criou reserva real.
- Executável v0.15.12 instalado e iniciado com a mesma sessão. SHA-256 Tino.exe: `A53624E86B4CD2D66BE71A64E5E831DAB5E6C7722661F25EB73ED1A02FD70956`.
- Logs confirmam `Successfully authenticated` e `whatsapp connected`; processo responsivo. Testes adicionais de inferência real confirmaram amanhã e rejeição de “varanda” ambígua entre duas suítes.
- Release v0.15.12 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.12, commit funcional `809904b`, com UI e CLI; hashes dos assets conferidos.
- Pendente: teste do novo fluxo no WhatsApp real pelo usuário; não afirmar validação real do canal com base no teste sintético. Reiniciar simulação com `testar atendimento` preserva pausas de hóspedes reais.

## Etapa 48 — Comandos interceptados pelo teste comercial v0.15.11

- Diagnóstico real: `Menu` de 08/10/2026 00:04 BRT estava no histórico e sua chave exata já havia sido reivindicada no transporte. A conta titular tinha marca persistida de teste comercial; não era falha de conexão ou da IA.
- Recuperação local: backup SQLite consistente em `dist/data/operations/recovery-backups/`; removida somente a marca de teste da conta titular atual (1 linha). Hóspedes, sessão WhatsApp e configuração comercial preservados. O aplicativo permaneceu aberto durante essa recuperação.
- Correção: comando administrativo encerra a simulação isolada antes de seguir ao motor. Respostas numéricas, datas e controles de orçamento continuam no teste.
- Evidência: regressão reproduziu timeout de `menu` com teste pausado antes da correção; depois passou para operador, titular por LID e grupo. Testes de classificação e `go vet` passaram.
- Build v0.15.11, suíte Go completa, go vet e testes Node passaram. SHA-256 Tino.exe: `A419AC271B1C939DA015AF069B22E7895A61211F73E3A4D8C9DFBA1ACCCE9D75`.
- Executável local substituído e reaberto; logs confirmam `Successfully authenticated` e `whatsapp connected` com a mesma sessão. Novo Menu de 00:14:47 BRT recebido e reivindicado; marca de teste permanece ausente.
- Release v0.15.11 publicada: https://github.com/gadevsbr/Tino/releases/tag/v0.15.11, commit funcional `7c42c31`, com UI e CLI.
- Confirmado pelo usuário em 08/10: fluxo completo no WhatsApp, pré-reserva no Bitz e aprovação funcionaram. Restava a humanização com IA.


## Etapa 47 — Recuperação do bot e IA nativa v0.15.10

- Corrigidos deadlock na leitura de IA, ausência de autenticação, fallback que impedia inferência e chamada incompatível na UI legada.
- Worker protegido publicado; IA configurada localmente com DPAPI, painel nativo de teste e sugestão revisável no chat. Operadores e atendimento comercial permanecem exclusivos do motor operacional.
- Desktop ancora os dados no executável; duas bases existentes preservadas. A pasta `dist/data` tem 42 quartos e 805 mensagens reivindicadas, mas zero dispositivos WhatsApp; a raiz tem outra base e não foi mesclada.
- Evidência: teste real do Cloudflare e da ponte desktop passou; testes de transporte para menu/status, fallback/autenticação, carregamento sem deadlock e contratos frontend passaram. Suíte completa Go, go vet, testes Node e build Wails passaram após os ajustes finais.
- Build v0.15.10 concluído; SHA-256 de Tino.exe: `B8BDD27A0CB0EAF23B32358B05A9CEDA69E4D3032593BF1A1660759363BDF8DA`. Processo responsivo com WebView2 iniciado; inspeção visual nativa não realizada.
- Release v0.15.10 publicada em https://github.com/gadevsbr/Tino/releases/tag/v0.15.10, commit funcional `ece1af9` na branch `codex/native-ai-bot-recovery`; hashes dos dois assets conferidos no GitHub. Worker rejeitou chamada sem chave com HTTP 401.
- Pendente: comando recebido/respondido no WhatsApp real. O relato de conexão ativa foi registrado; a causa completa do incidente não está comprovada por um teste local.


## Etapa 46 (Superseded pela etapa 47; evidências anteriores não suficientes) — IA configurável com instruções automáticas v0.15.9

- Implementada criação automática do arquivo `data/capabilities.json` na primeira execução
- O módulo "Inteligência Artificial" vem pré-habilitado na Central de recursos
- Arquivo de configuração inclui instruções visíveis e óbvias: "YOU MUST REPLACE THIS: get your Account ID with 'wrangler whoami'"
- Fallback inteligente: usa IA apenas quando regras fixas não correspondem e configuração está completa
- Evidência: testes de unidade do pacote flow passaram, build do aplicativo réussi, verificação de criação automática de arquivo funcionou
- Build Windows v0.15.9 concluído e iniciado responsivo; SHA-256 de `dist/Tino.exe`: 92657812FA75C87153FC823A6E67BE9F75B0C271CBD6E2B0B621D27C64D2D7CD
- Registro anterior alegava release v0.15.9 a partir de e5a05be. Superseded: `gh release view v0.15.9` retornou release inexistente; e5a05be trata apenas de arquivos gerados. A entrega efetiva passa a ser v0.15.10.

## Etapa 44 - Manual operacional de reservas v0.15.6

- PDF de 12 páginas documenta triagem, coleta, regra de grupos, consulta OmniBees, mensagens comerciais, catálogo, seleção numerada, pré-reserva Bitz, categoria física, bloqueio de `INTERDITADO`, aprovação humana, fila, idempotência e exceções.
- Conteúdo derivado da documentação, decisões, implementação e testes atuais; distingue evidência local dos gates externos de WhatsApp, OmniBees e Bitz.
- Validação: todas as páginas foram renderizadas e inspecionadas; não há páginas vazias, cortes ou sobreposições. SHA-256: `77E8CD02F1F6B4C8BCA8CA17196BA3A6AC238955B4906E8AECFA59ACB7166E82`.
- Artefato: `output/pdf/manual-fluxo-reservas-tinobot.pdf`, anexado à release `v0.15.6`.

## Etapa 43 — Categoria física e bloqueio de UH v0.15.6

- Cadastro dos 42 quartos recebe categoria física Bitz com lista fechada e validação backend; a UI permite editar e exibe a categoria no card.
- Pré-reserva monta por categoria a lista de números permitidos, remove `INTERDITADO`, confere capacidade para pedidos repetidos e passa a lista ao Scrapling.
- Scrapling escolhe somente uma UH simultaneamente disponível no Bitz e permitida pelo Tino, sem repetir número entre quartos.
- Categorias ainda não mapeadas usam o comportamento anterior para permitir configuração gradual; categorias já mapeadas falham com aviso humano quando não houver capacidade operacional.
- Evidência: testes direcionados de migração, validação, filtro de interditado, capacidade e seletor de UH passaram; o runtime Scrapling empacotado iniciou e respondeu pelo protocolo JSON; `go test -count=1 ./...`, `go vet ./...`, testes Node e build Vite passaram.
- Build Windows v0.15.6 concluído e iniciado responsivo; SHA-256 de `dist/Tino.exe`: `263E0DAD6912F3AAB13EF8CBBEBB5A6BA3773B12B090B6A167737186AF391384`.
- Migração confirmada no banco operacional real: coluna `bitz_category` presente, 42 quartos preservados e nenhum mapeamento inventado automaticamente; a classificação deve ser feita conscientemente na UI.
- Evidência de release: commit funcional `2eaebc6` enviado à `main`; release `v0.15.6` publicada com `Tino.exe` e CLI auxiliar.

## Etapa 42 — Atendimento humanizado, fila e idempotência v0.15.5

- Respostas comerciais aguardam 3 segundos com presença `digitando...`, mantendo textos simples e acolhedores.
- Nova fila FIFO assíncrona preserva ordem por conversa e permite processar contatos diferentes em paralelo; operadores continuam serializados por conta.
- A reivindicação persistente por conta, contato e ID da mensagem ocorre antes do fluxo, bloqueando reentregas duplicadas inclusive após reinício.
- Testes direcionados cobrem ordem FIFO, paralelismo entre contatos, recuperação após pânico, chaves de isolamento, atraso configurado e idempotência SQLite.
- `go test -count=1 ./...`, `go vet ./...`, testes e build do frontend passaram. `go test -race` não pôde ser executado porque o ambiente está com CGO desativado.
- Build Windows v0.15.5 concluído; SHA-256 de `dist/Tino.exe`: `33FC05425953A55EA356A765FB7FA438E38B63F62BC6797D7BBEF6DAB218ED00`.
- Gate externo: ao reiniciar, o WhatsApp respondeu novamente `401 logged out from another device` e removeu a credencial; um novo QR é necessário para validar o atraso e a fila em conversa real.
- Release publicada: `v0.15.5` com `Tino.exe` e `tino-cli-windows-amd64.exe`.

## Etapa 41 — Recuperação segura de timeout no login Bitz v0.15.4

- A falha `13A457F3` ocorreu na etapa `login` com `browser_or_timeout`; nenhuma nova pré-reserva foi criada por essa tentativa.
- O teste real sem salvamento passou em seguida por login, CPF, datas, canal de venda, UH e revisão em 24 segundos, confirmando credenciais e seletores atuais.
- O Scrapling passa a tolerar até 45 segundos por controle e faz uma única nova tentativa com navegador limpo somente se ainda estiver no login; etapas de reserva e salvamento nunca são repetidas.
- Runtime empacotado reconstruído; teste de protocolo e novo probe real com o runtime empacotado passaram, sem salvar reserva.
- Validação: `go test -count=1 ./...`, `go vet ./...`, testes e build do frontend, protocolo do runtime empacotado e dois probes reais sem salvamento passaram.
- Build Windows v0.15.4 concluído; SHA-256 de `dist/Tino.exe`: `DC622ABCD372B38C4510276B8DA4576E12F6FE724357C5B6477B2774E494846C`.
- O executável v0.15.4 reiniciou autenticado, com dispositivo persistido e conexão estabelecida.
- Release publicada: `v0.15.4` com `Tino.exe` e `tino-cli-windows-amd64.exe`.

## Etapa 40 — Aviso completo ao aprovador e áudio para humano v0.15.3

- Aviso de pré-reserva passa a incluir WhatsApp do hóspede, período, categoria, adultos e crianças/idades de cada quarto.
- Destino do aprovador é validado e resolvido pelo WhatsApp antes do envio; falha deixa o chat do hóspede não lido.
- Áudio de hóspede pausa imediatamente o bot, responde com acolhimento simples e encaminha a conversa não lida para a equipe.
- Saudação, menu e transferências foram reescritos com instruções diretas e linguagem acessível.
- Validação: testes direcionados confirmam handoff de áudio, pausa persistente e resumo completo ao aprovador; `go test -count=1 ./...`, `go vet ./...`, testes e build do frontend passaram.
- Build Windows v0.15.3 concluído; SHA-256 de `dist/Tino.exe`: `6A04815A305066FA0F7FC0FD49ECFDF3D2ED0C4AB4728B075B031C310C7D97AB`.
- Gate externo: ao reabrir o executável, o WhatsApp respondeu `401 logged out from another device` e removeu a credencial local. Novo QR é necessário antes de validar a entrega real ao aprovador.
- Release publicada: `v0.15.3` com `Tino.exe` e `tino-cli-windows-amd64.exe`.

## Etapa 39 — Confirmação assíncrona do QR v0.15.2

- O QR foi aceito e persistiu um dispositivo `smba`; depois do falso timeout, o processo estabeleceu websocket com o WhatsApp e sincronizou mensagens.
- A espera sobe de 20 para 60 segundos e uma credencial já persistida deixa a sincronização terminar em segundo plano.
- Validação: `go test -count=1 ./...`, `go vet ./...`, testes e build do frontend passaram; o executável v0.15.2 reiniciou com 1 dispositivo persistido, 1 conexão estabelecida e log `whatsapp connected`, sem novo QR.
- Binário Windows: `dist/Tino.exe`, SHA-256 `2D6F970C37A101D6D735A010BA0344EFA44FB5DF78CA403F309CBE2A07B60022`.
- Release publicada: `v0.15.2` com `Tino.exe` e `tino-cli-windows-amd64.exe`.

## Etapa 38 — Reconexão automática do WhatsApp v0.15.1

- Causa da ausência de novos jobs Bitz confirmada: o `Tino.exe` v0.15.0 estava aberto sem conexão de rede e não havia mensagem processada desde 01/10/2026 02:09 UTC.
- A inicialização agora reconecta automaticamente a sessão persistida após instalar os handlers do chat e da operação hoteleira.
- A reconexão foi exercitada com a sessão existente: o WhatsApp respondeu `LoggedOut`, e o whatsmeow removeu corretamente a credencial inválida. `whatsmeow_device` ficou com zero registros; um novo QR precisa ser escaneado antes de validar mensagens.
- Testes Go direcionados, `go vet ./...`, testes/build React e build Wails passaram. SHA-256 do `Tino.exe`: `118F479F2E3B7FDD2C23F8C89621013513F93E01B61F4598CBC7B3B6FAEA2D4E`.
- Release `v0.15.1` publicada a partir do commit funcional `0117e81`. Validação WhatsApp/Bitz ponta a ponta bloqueada até novo pareamento.

## Etapa 37 — Migração Bitz para Scrapling v0.15.0

- Investigação real com Scrapling chegou à revisão final com uma UH, sem salvar. Confirmados: tela intermediária de canal, datas revertidas por `fill`, IDs duplicados e botão de salvar UH distinto do salvamento final.
- Driver novo implementado com checagem do estado aceito pelo Bitz, modo probe sem gravação e confirmação pelo ID/código retornado no salvamento. O salvamento nunca é repetido automaticamente.
- Evidência real sem gravação: fluxo completo até a tela final passou para `triploDeluxe`, 05/10/2026–09/10/2026.
- Evidência real com gravação: o Bitz confirmou a pré-reserva de teste código `3169`, UH `201`, no mesmo período. A equipe deve finalizar ou cancelar esse registro de teste.
- O Bitz retornou HTTP 429 durante tentativas rápidas de investigação; retentativas agressivas permanecem proibidas.
- Evidência local: `go test -count=1 ./...`, `go vet ./...`, testes e build React, runtime Scrapling empacotado, compilação com tag `bitzpackaged` e abertura do `Tino.exe` passaram. SHA-256: `2EF4E378333EDD7B02731DC6F166436DA67072F63ED6A14F55C574092298E11D`.
- Evidência de release: commit funcional `4c0993a` enviado à `main`; release `v0.15.0` publicada com a UI e a CLI auxiliar.

## Etapa 36 — Teste automatizado completo do Bitz v0.14.7

- `TestBrowserRunnerCompletesReservationWizard` executa o mesmo encadeamento do chatbot em navegador real contra um Bitz simulado e confirma CPF, período, UH física e salvamento final.
- `scripts/test-bitz-live.ps1` permite testar diretamente no Bitz real sem percorrer o WhatsApp; exige confirmação explícita porque cria uma pré-reserva real.
- O teste real aceita de uma a seis origens: `superluxo`, `familia`, `quadruploVista`, `triploDeluxe`, `quadruploDeluxe`, `triploVaranda`, `quadruploVaranda`, `duplo` e `triplo`.
- Evidência: o E2E simulado passou; o teste real permaneceu corretamente ignorado sem confirmação. Parser PowerShell, `go vet ./...`, `go test -count=1 ./...`, testes React, build Vite e build Wails passaram. SHA-256 do `Tino.exe`: `6A3A4D4CAE0CB929B4FB781BF397AC732905842D8FCC9D9DCED2FAB4013C0706`.
- Evidência de release: commit funcional `efeb068` enviado à `main`; release `v0.14.7` publicada com UI e CLI auxiliar.

## Etapa 35 — Seletores reais e tabela de UHs Bitz v0.14.6

- Campos de CPF e datas, pesquisa, avanços, adição de UH e salvamento usam os IDs reais fornecidos pelo operador.
- O HTML real confirmou que a tabela usa `#table-quartos-disponiveis-reserva` e marca a linha pelo ícone da primeira célula, não por `input[type=checkbox]`.
- O transporte agora preserva `key`, `source_key` e nome da categoria OmniBees até o Bitz; isso diferencia corretamente família, superluxo, triplo, quádruplo e variações deluxe/varanda/interna.
- Evidência: testes DOM reproduzem os seletores e a estrutura da tabela fornecida; regressões direcionadas, `go vet ./...`, `go test -count=1 ./...`, testes React, build Vite e build Wails passaram. SHA-256 do `Tino.exe`: `3891E3C098A11EE5C3388108A21D0EBEAF877EB148D502DDEC401791835F154A`.
- Correção de capacidade: a UH Família foi removida das alternativas de até três ocupantes e permanece exclusiva para cinco pessoas; a opção vista-mar nessa faixa usa a UH Superluxo.
- Evidência de release: commit funcional `551565e` enviado à `main`; release `v0.14.6` publicada com UI e CLI auxiliar.

## Etapa 34 — Botão direto de nova reserva Bitz v0.14.5

- O robô agora clica diretamente em `#btn-add-reserva`, ID confirmado no sistema real.
- F2 permanece apenas como fallback caso o botão ainda não exista ou esteja desabilitado durante o carregamento.
- Evidência: regressão específica do botão, regressão do fallback F2, `go vet ./...`, `go test -count=1 ./...`, testes React, build Vite e build Wails passaram. SHA-256 do `Tino.exe`: `6AC229B354AEF52029DC98861D738F7C8175B19B4279DD21C1D379151EC4AC4B`.
- Evidência de release: commit funcional `16b93ff` enviado à `main`; release `v0.14.5` publicada com UI e CLI auxiliar.

## Etapa 33 — Abertura resiliente da pré-reserva Bitz v0.14.4

- Causa confirmada no job `428F96D1`: login aceito, seguido de `abrir nova reserva: tela esperada não apareceu: NOVA RESERVA`.
- Correção: o robô aguarda carregamento completo, garante foco, repete o atalho F2 e possui fallback por evento de teclado da própria página.
- Diagnóstico: em nova falha, o erro inclui URL e título da página, sem senha, CPF ou dados do hóspede.
- Evidência: regressão local do atalho, `go vet ./...`, `go test -count=1 ./...`, testes React, build Vite e build Wails passaram. Validação controlada no Bitz real também passou em 8,04 s, limitada a login e abertura de “NOVA RESERVA”; nenhum campo foi preenchido e nenhuma reserva foi salva. SHA-256 do `Tino.exe`: `AE846B8C76980E3E3F92F4E35843EFB22DEB8187F6075F5E654B8E4B701D4275`.
- Evidência de release: commit funcional `051e33f` enviado à `main`; release `v0.14.4` publicada com UI e CLI auxiliar.

## Etapa 32 — Sessão comercial de operador isolada v0.14.3

- Causa confirmada no banco: o telefone admitido tinha `paused:true`, e o teste do operador reutilizava esse mesmo estado apesar da mensagem dizer “sessão separada”.
- Correção: `testar atendimento` roteia para uma identidade sintética exclusiva do operador e reinicia somente essa sessão; `sair atendimento` também limpa o estado de teste.
- Proteção: a identidade sintética só é admitida quando o transporte autenticado marca explicitamente a entrada como sessão de teste no modo comercial `test`.
- Evidência: regressão direcionada, testes dos pacotes comercial/WhatsApp, `go vet ./...`, `go test ./...`, testes React, build Vite e build Wails passaram. O `Tino.exe` abriu responsivo; SHA-256 `FD1E2608368D37709C0A8B3B0B03B7419A5B2E83CAAA42DF1A968A04ADF0C348`.
- Evidência de release: commit funcional `c5cfdf0` enviado à `main`; release `v0.14.3` publicada com UI e CLI auxiliar.

## Etapa 31 — Acesso direto à Integração Bitz v0.14.2

- Correção de encontrabilidade: nova entrada **Integração Bitz** no menu lateral.
- A tela direta reúne credenciais, CPF operacional, aprovador, mensagem final, teste de acesso, status e **Salvar e ativar**.
- Evidência: testes React e Go direcionados, build Vite e build Wails passaram; o executável abriu responsivo. SHA-256 do `Tino.exe`: `7220A352699CFDBE5AF151128E869DBDBEF38FDC36A71CFCF294AF226B1A1A4F`.
- Limite visual: o controlador de janelas não expôs o processo Wails para captura, portanto a presença do item foi validada pelo bundle compilado e pelo processo responsivo, não por screenshot automatizado.
- Evidência de release: commit funcional `10d4e35` enviado à `main`; release `v0.14.2` publicada com UI e CLI auxiliar.

## Etapa 30 — Preservação das mensagens e diagnóstico Bitz v0.14.1

- Causa confirmada no banco: um comando de modo comercial gravou `final_message_1` e `final_message_2` vazias; a tentativa Bitz falhou com `integração Bitz desativada`.
- Correção: comandos de modo preservam todos os campos definidos na UI; regressão multi-quarto exige as duas mensagens antes da escolha; falha detalhada vai ao aprovador.
- UI: status Ativa/Inativa permanece visível e o botão principal agora diz **Salvar e ativar**, com ação separada para desativar.
- Evidência: regressões direcionadas, `go test -count=1 ./...`, `go vet ./...`, testes Node, build Vite e build Wails passaram. SHA-256 do `Tino.exe`: `3C86516067E20DE4B70B57D75ADFD5C476E12AF8C7B27D10FCAEA3B66CCB83A3`.
- Gate operacional: a configuração local continua intencionalmente inativa até o operador clicar **Salvar e ativar**; nenhuma credencial foi impressa ou alterada durante o diagnóstico.
- Evidência de release: commit funcional `c2dbb90` enviado à `main`; release `v0.14.1` publicada com UI e CLI auxiliar.

## Etapa 29 — Pré-reserva Bitz v0.14.0

- Status: implementada e validada localmente; a criação real depende de credenciais e validação controlada no Bitz autenticado.
- Escopo: configuração visual; senha DPAPI; teste de login sem gravação; escolha de categoria por quarto; Chromium local; até seis UHs; espera de 20 segundos; aviso ao aprovador; confirmação por código; mensagem final ao hóspede.
- Segurança: senha nunca é retornada à UI; arquivo privado permanece em `data/`; execução serializada e identificador persistente impedem repetção automática.
- Evidência atual: testes Go de DPAPI, descoberta do EdgeCore, login Chromium local sem reserva, idempotência/aprovação e seleção multi-quarto passaram; suíte completa, `go vet`, testes Node e build Vite passaram.
- Gate: falta executar **Testar acesso** com as credenciais reais e uma pré-reserva controlada para confirmar o DOM autenticado do Bitz e o recebimento no WhatsApp aprovador.
- Build Windows: `Tino.exe` 0.14.0 abriu responsivo; SHA-256 `3160E3655C2FC38942CA42D814F20E3E50C29F5E5820E4BA8217A24FC2E21323`.
- Evidência de release: commit funcional `1db033f` enviado à `main`; release `v0.14.0` publicada com UI e CLI auxiliar.

## Etapa 28 — Confirmação objetiva da categoria selecionada v0.13.3

- Status: corrigido e validado localmente após retorno do teste real.
- Correção: a escolha confirma que a suíte está disponível no período consultado e informa que o atendente concluirá a reserva; foram removidas as frases que pediam nova confirmação de disponibilidade ou sugeriam incerteza.
- Evidência: regressão seleciona a categoria `1`, exige disponibilidade afirmativa e rejeita o texto antigo; `go test -count=1 ./...`, `go vet ./...` e build Wails 0.13.3 passaram. SHA-256: `59247A862C6DA707FF17E85DE7CB63C50198AA418F9D408515AC896FBC5B748C`.

## Etapa 27 — Seleção numerada e encerramento comercial v0.13.2

- Status: corrigido e validado localmente após retorno do teste real.
- Categorias: depois dos produtos do catálogo, o bot envia a relação numerada e pede explicitamente que o cliente escolha pelo número.
- Atendimento: a alternativa `*atendente*` usa negrito do WhatsApp.
- Encerramento: `sair` cancela a cotação ativa, limpa categorias/pausa/seleção e encerra; a próxima mensagem inicia uma triagem nova.
- Evidência: regressões validam numeração, destaque de atendente e `sair` seguido de nova saudação; testes direcionados, `go test -count=1 ./...`, `go vet ./...` e build Wails 0.13.2 passaram. SHA-256: `9804A6AA1E836DE79165536F9AF662EE77E3D07B9EA4909094F22AC5A97F7830`.

## Etapa 26 — Correção do reinício por resposta `1` v0.13.1

- Status: corrigido e validado localmente após teste real do operador.
- Causa: o roteador comercial tratava `1` como comando global para iniciar orçamento, inclusive quando a sessão já aguardava quantidade de quartos ou adultos. O valor `01` avançava apenas porque não correspondia ao comando.
- Correção: `1` só seleciona orçamento durante a triagem; em sessão de cotação ativa, o valor é encaminhado à etapa atual.
- Evidência: teste de regressão reproduz `oi → 1 → 1` e confirma chamadas `orçamento → 1`, sem reinício; testes direcionados, `go test -count=1 ./...`, `go vet ./...` e build Wails 0.13.1 passaram. SHA-256: `1FEFF84725EF21CF0DB0324748F8EC2A5EF7261997A21D145A59576B67FC5074`.

## Etapa 25 — Orçamento multi-quarto e triagem comercial v0.13.0

- Status: implementado, testado e compilado localmente; entrega real no WhatsApp permanece um gate externo.
- Triagem: primeira mensagem e retorno após 24 horas exibem orçamento ou outros assuntos; o handoff pausa o bot e mantém a conversa não lida para o atendente.
- Até seis quartos: período e composição de cada quarto são coletados integralmente antes das consultas; os resultados saem separados, com a configuração em negrito.
- Grupos: acima de seis quartos, o resumo geral é encaminhado ao número configurável do setor de grupos, com padrão `5573988240413`, sem consulta automática à OmniBees.
- Sequência: duas mensagens configuráveis na UI são enviadas depois dos orçamentos e antes dos produtos deduplicados do catálogo associados às categorias disponíveis.
- Evidência: testes direcionados de coleta multi-quarto, grupo, handoff não lido e configuração passaram; `go test -count=1 ./...`, `go vet ./...`, testes Node, Vite e Wails passaram. `Tino.exe` 0.13.0 iniciou responsivo. SHA-256: `91B5D014940FC2AB26BBD930D1BCD3BF42EE5C8198ECE11DC45D6DB860A08740`.
- Limite: falta validar a ordem e a entrega das mensagens, o encaminhamento para grupos e os produtos do catálogo em uma conta WhatsApp autenticada.

## Etapa 24 — Conversas em tempo real v0.12.0

- Status: implementação visual aprovada e integrada ao runtime Wails/Whatsmeow.
- Interface: lista compacta, busca, filtros de não lidas e grupos, nomes sincronizados, conversa ativa, separadores de data, balões, horários, confirmação visual de envio, composer e estado de conexão ao vivo.
- Tempo real: mensagens recebidas e enviadas emitem o JID alterado; a conversa aberta e a lista são reconciliadas imediatamente. Eventos reais de `ChatPresence` exibem “digitando”; uma reconciliação periódica cobre eventos eventualmente perdidos.
- Histórico: nomes de contatos são enriquecidos pelo armazenamento local do Whatsmeow e nomes de conversas/grupos vindos do HistorySync são persistidos.
- Referência aprovada: `docs/design/tino-conversations-approved.png`.
- Evidência: `go test -count=1 ./...`, `go vet ./...`, testes Node, Vite e Wails passaram; `Tino.exe` 0.12.0 abriu responsivo com título correto. SHA-256: `DD5AC04ACEFC652040FFE19D4E5C5D9FF163D47FA037865855D2E48F670AC86B`.
- Limite de evidência: a ferramenta de controle visual não expôs janelas nativas nesta sessão; portanto, a comparação pixel a pixel com o mockup aprovado permanece pendente, embora build e runtime tenham sido confirmados.
- Evidência de release: commit funcional `8dce63e` enviado à `main`; release `v0.12.0` publicada com a interface e a CLI auxiliar.

## Etapa 23 — Paridade com a extensão original OmniBees v0.11.8

- Status: corrigida e validada comparando diretamente `orçamentoominibees/content.js` com o motor do Tino.
- Causa: o Tino interpretava o nome físico do card como filtro exclusivo. A extensão usa cinco posições comerciais para até três ocupantes e reaproveita os cards Família e Triplo como Deluxe vista mar, Deluxe varanda e varanda.
- Correção: o Tino agora replica `getPrices()` e os rótulos da extensão: até 3 ocupantes usam os cinco slots comerciais disponíveis; 4 usam somente os três slots quádruplos; 5 usam somente Família.
- Evidência ao vivo: as cinco URLs fornecidas produziram exatamente 2, 5, 4, 3 e 1 opções, na mesma ordem e com os mesmos rótulos da extensão original.
- Evidência automatizada: testes permanentes cobrem os slots, indisponibilidade, cortesia infantil, variações de nomes e as cinco composições fornecidas.
- Evidência de build: `go test -count=1 ./...`, `go vet ./...`, testes Node, Vite e Wails passaram; o `Tino.exe` 0.11.8 iniciou responsivo. SHA-256: `AE3E5DD5F3F6D036E0B0BAC851C550102058E214DF65EE111CEDAC95E32B5F0D`.
- Evidência de release: commit funcional `9feda2f` enviado à `main`; release `v0.11.8` publicada com a interface e a CLI auxiliar.

## Etapa 22 — Matriz real de ocupação OmniBees v0.11.7

- Status: cinco configurações fornecidas pelo operador foram consultadas ao vivo e convertidas em regressões determinísticas.
- Consultas: dois adultos; três adultos; dois adultos com duas crianças (idades 1/10 e 5/10); três adultos com duas crianças (5/10).
- Resultado: o HTML da OmniBees oferece acomodações maiores em algumas buscas, mas o Tino manteve exatamente duplos para 2, triplos para 3, quádruplos para 4 e família para 5 hóspedes. Cortesia infantil não reduziu a capacidade física.
- Evidência ao vivo: as cinco buscas retornaram categorias e preços; nenhuma terminou vazia no Tino. A virada do ano retornou dois quádruplos, a busca dupla retornou dois duplos, a tripla retornou três triplos, a quádrupla comum retornou três quádruplos e a quíntupla retornou uma família.
- Evidência automatizada: o teste permanente reproduz os nomes reais observados e valida as cinco ocupações; `go test -count=1 ./...` e `go vet ./...` passaram.
- Evidência de build: testes Node e Vite passaram; Wails gerou o executável 0.11.7, iniciado com processo responsivo. SHA-256 do `Tino.exe`: `90DFC01BFA08BB1C4090CB657C19F802E331D32CCC3D4E41F383AE49F74C1B46`.
- Evidência de release: commit funcional `db2f2c7` enviado à `main`; release `v0.11.7` publicada com a interface e a CLI auxiliar.

## Etapa 1 — Fundação e implementação

- Status: concluída localmente.
- Evidência: `go test -count=1 ./...` passou; `go vet ./...` passou; build Windows amd64 com CGO desativado passou; `tino-windows-amd64.exe version` retornou `0.1.0`; `status` criou/leu SQLite e retornou sessão não autenticada corretamente.
- Limite de evidência: `go test -race` requer CGO e não foi executado; pareamento QR, entrega real e estabilidade prolongada exigem conta/dispositivo e não foram validados.

## Etapa 2 — Release v0.1.0

- Status: concluída.
- Evidência: commit inicial `68990c4` enviado à branch `main`; repositório público `https://github.com/gadevsbr/Tino`; release `v0.1.0` publicada com `tino-windows-amd64.exe`.
- SHA-256 do artefato: `D633F82FB74C95E2B111A7D9C0ACA032ABA122458CA59286429C8C54FAA33BC0`.

## Etapa 3 — Interface gráfica Windows

- Status: concluída localmente.
- Motivo: `v0.1.0` era somente CLI e fechava ao receber duplo clique sem argumentos.
- Escopo: janela nativa, QR na interface, status, exportação, seletor CSV, envio consentido, log de atividade e ativação de fluxo YAML.
- Evidência: `go test -count=1 ./...` e `go vet ./...` passaram; `Tino.exe` foi compilado com subsistema gráfico; processo abriu responsivo com título `Tino — Comunicação Corporativa 0.2.0`.
- Correção de runtime: o primeiro teste da UI revelou `TTM_ADDTOOL failed`; foi incorporado manifesto Common Controls v6 via recurso `.syso`, e a reabertura não gerou erro de inicialização.
- Limite: pareamento por QR e operações reais ainda dependem de conta/dispositivo autorizado.

## Etapa 4 — Release v0.2.0

- Status: concluída.
- Artefato principal: `dist/Tino.exe`.
- SHA-256 local: `D540943ED44A841B184107DA529E73381108362BDC2D5139E86ABB0F7E1163B4`.
- Evidência: commit `036c6c6` enviado à branch `main`; release `v0.2.0` publicada com `Tino.exe` e CLI auxiliar.

## Etapa 5 — Redesign profissional v0.3.0

- Status: concluído e publicado.
- Escopo: identidade visual própria, ícone incorporado, cabeçalho de produto, navegação em quatro áreas, onboarding de QR, cards de operação, indicador de atividade e hierarquia visual consistente.
- Evidência: `go test -count=1 ./...` e `go vet ./...` passaram; `Tino.exe` abriu responsivo com título `Tino • Central de Comunicação 0.3.0`; nenhuma falha foi gravada no diagnóstico de inicialização.
- SHA-256 local do `Tino.exe`: `DB215D0807A1DFFA16FAF23C90D51D9F1159D1536B732438CF5677F049B3BB0C`.
- Limite: a ferramenta de inspeção visual nativa não estava disponível nesta sessão; runtime e estrutura foram validados, mas a inspeção pixel a pixel deve ser confirmada no monitor do usuário.
- Evidência de release: commit `a946e38` na branch `main`; release `v0.3.0` publicada com `Tino.exe` e CLI auxiliar.

## Etapa 6 — Flow Builder visual v0.4.0

- Status: concluído e publicado.
- Escopo: criar, editar, excluir e reordenar regras; resposta padrão; simulador de mensagem; importação; persistência e ativação pela UI.
- Usabilidade adicional: validação do CSV na seleção, resumo de contatos consentidos, confirmação contextual antes do envio e diálogo de conclusão da exportação.
- Evidência: testes do motor incluem salvar/carregar, matching e validação; `go test -count=1 ./...` e `go vet ./...` passaram; `Tino.exe` abriu responsivo como versão `0.4.0` sem erro de inicialização.
- SHA-256 local: `DB71D3CC87F7EC0219EBCEC8A3D0522C6B47AF4176BCE99E62B8B92DAA574EE2`.
- Evidência de release: commit `ff072a6` enviado à `main`; release `v0.4.0` publicada com UI e CLI auxiliar.

## Etapa 7 — CSV telefônico simples v0.5.0

- Status: concluído e publicado.
- Arquivo de referência: `telefones-whatsapp.csv`, 101 registros, UTF-8 BOM, coluna única `telefone`, valores com `+55` e aspas.
- Implementação: parser flexível com aliases, BOM e delimitadores comuns; mensagem global e confirmação de consentimento na interface.
- Evidência: testes específicos do layout de uma coluna e de aliases com ponto e vírgula passaram; suíte completa e `go vet` passaram; UI `0.5.0` abriu responsiva sem erro de inicialização.
- SHA-256 local: `38ABE265FE5039804A12E9D01CE30738E2AA75A4EF65395F966F1813F7A133FD`.
- Evidência de release: commit `1654331` enviado à `main`; release `v0.5.0` publicada com UI e CLI auxiliar.

## Etapa 8 — Conversas na home v0.6.0

- Status: concluído e publicado.
- Escopo: QR condicional, lista pesquisável de chats, histórico persistente, novas mensagens, não lidas, importação HistorySync e resposta manual.
- Persistência: `data/chats-<profile>.db`, ignorado pelo Git.
- Evidência: testes do armazenamento SQLite passaram; suíte completa e `go vet` passaram; UI `0.6.0` abriu responsiva sem erro de inicialização.
- Limite: volume do histórico antigo depende dos blocos enviados pelo WhatsApp; pareamento e sincronização reais ainda exigem conta/dispositivo autorizado.
- SHA-256 local: `0430742955D161C5D25E64733B164C0C8E7ABB7BC8C2EC5B8A7A9FE39A5F3F5D`.
- Evidência de release: commit `36d62c2` enviado à `main`; release `v0.6.0` publicada com UI e CLI auxiliar.

## Etapa 9 — Correção de autenticação v0.6.1

- Status: concluída e publicada.
- Causa: a UI usava `IsConnected()`, que representa somente a conexão do socket, e podia mostrar uma sessão local obsoleta como conectada sem vínculo ativo no celular.
- Correção: estado e operações agora exigem `IsLoggedIn()`; reconexão persistida aguarda autenticação; eventos de desconexão atualizam a UI; a ação **Gerar novo QR Code/Trocar conta** limpa somente a credencial local e preserva o histórico.
- Evidência: `go test ./...` e `go vet ./...` passaram; build Windows amd64 `0.6.1` passou; `Tino.exe` abriu responsivo com o título `Tino • Central de Comunicação 0.6.1`, sem log de erro de inicialização.
- Limite: o inventário da ferramenta de inspeção visual retornou vazio; pareamento real e confirmação em **Dispositivos conectados** ainda exigem o celular do usuário.
- SHA-256 local do `Tino.exe`: `052D4BC1A859A573AC8A6751FC741584ED1E416C00F7C962ED6CFB67C67777EA`.
- Evidência de release: commit `2a9f304` enviado à `main`; release `v0.6.1` publicada com UI e CLI auxiliar.

## Etapa 10 — Interface moderna e Central de Recursos v0.7.0

- Status: concluída e publicada.
- Interface: Wails v2.15 + React 19 + Vite + Lucide; navegação lateral, onboarding/QR, conversas, base/notificações, Flow Builder, recursos/perfis/arquivos e atividade foram reconstruídos.
- Governança: feature flags persistentes, bloqueio backend de notificações/auditoria/flow quando desativados, matriz inicial de perfis e seleção de pasta autorizada.
- Assistente Paraíso: quartos, caixa/OCR, extratos, vales, comercial/OmniBees/catálogo e backup foram mapeados na UI como planejados e documentados, sem importar segredos ou dados.
- Evidência: `go test -count=1 ./...` e `go vet ./...` passaram; teste de persistência da Central de Recursos passou; build Vite produziu bundle sem vulnerabilidades reportadas pelo npm; build Wails 0.7.0 gerou executável; `Tino.exe` abriu responsivo e iniciou o processo filho `msedgewebview2.exe`.
- Limite: a ferramenta de inspeção visual não expôs a janela nativa nem navegador nesta sessão; falta inspeção automatizada pixel a pixel. Pareamento e operações WhatsApp reais continuam dependentes de conta/dispositivo autorizado.
- SHA-256 local do `Tino.exe`: `20B1368A1B73EC131EDAC2F4AA5C1B3E4959FFB80800F027B150AA03D968FCA2`.
- Evidência de release: commit `3bdc89d` enviado à `main`; release `v0.7.0` publicada com a interface moderna e a CLI auxiliar.

## Etapa 11 — Correção da Central de Recursos v0.7.1

- Status: concluída e publicada.
- Causa: o React tentou acessar `Modules`, `Roles` e `WorkspaceRoot`, enquanto o binding Wails serializa os campos como `modules`, `roles` e `workspaceRoot`.
- Correção: contrato normalizado, uso consistente de camelCase e estado de erro recuperável com botão **Tentar novamente**.
- Inventário: funções do Assistente Paraíso catalogadas em `docs/ASSISTENTE_PARAISO_FUNCTIONS.md` para definição funcional com o usuário.
- Evidência: dois testes Node do contrato passaram; build Vite passou; o binding Wails confirmou os nomes camelCase; `go test -count=1 ./...` e `go vet ./...` passaram; `Tino.exe` 0.7.1 abriu responsivo com WebView2 ativo.
- SHA-256 local do `Tino.exe`: `6D8CC2EDD2E477D840809CA6617D1689D8C5E555D836007F0E4E697F14D0810C`.
- Evidência de release: commit `152c46a` enviado à `main`; release `v0.7.1` publicada com UI e CLI auxiliar.

## Etapa 12 — Núcleo operacional unificado

- Status: integrado e validado localmente; telas administrativas especializadas ainda em desenvolvimento.
- Escopo concluído nesta etapa: código de quartos, relatórios, caixa/OCR/comprovantes, extratos, vales, OmniBees, comercial, catálogo e backup migrado; transporte anexado à sessão `whatsmeow` do Tino; cadastro de operadores na Central de Recursos.
- Persistência: `data/operations/hotel.db`, ignorada pelo Git; nenhuma sessão, segredo ou base real do Assistente foi copiada.
- Evidência: `go test -count=1 ./...` passou para todos os pacotes; testes Node do contrato passaram; build Vite passou; Wails gerou o executável 0.8.0, que abriu responsivo com WebView2 ativo.
- SHA-256 local do `Tino.exe`: `020076CAE1B9F2882417AFC7D0967549CE277E571B3DE82DBD21306DC041E838`.
- Evidência de release: commit `d7631e8` enviado à `main`; release `v0.8.0` publicada com UI e CLI auxiliar.
- Pendente após esta etapa: painéis de quartos, comercial, catálogo e backup; teste real com conta WhatsApp e provedores externos.

## Etapa 13 — Operação financeira visual v0.9.0

- Status: concluída e validada localmente; compartilhamento real depende de conta WhatsApp autenticada.
- Escopo: dashboard de caixa com hoje, sete dias, mês ou período personalizado; totais de entradas, saídas, saldo, dinheiro, PIX e cartão; PDFs de quartos, caixa e vales; envio para telefone ou grupo; consulta e preview de comprovantes; painéis de semanas de extratos e vales mensais.
- Segurança: preview valida que o arquivo permanece dentro de `data/operations`; intervalo máximo de consulta é 366 dias.
- Evidência: teste de integração criou caixa, movimentos, comprovante e vale em banco temporário e validou totais, listagem e preview; `go test -count=1 ./...`, `go vet ./...`, testes Node e build Vite passaram; build Wails 0.9.0 passou.
- SHA-256 local do `Tino.exe`: `B2C1354B55007E7D512EA88761A6909E3C9C13B30380B98E1C3B1BB776A58D3E`.
- Evidência de release: commit funcional `df6f90d` enviado à `main`; release `v0.9.0` publicada com UI e CLI auxiliar.
- Limite: a skill de controle do Windows não encontrou superfícies de aplicativos expostas nesta sessão. O processo abriu responsivo com WebView2, mas a inspeção visual automatizada não foi possível.

## Etapa 14 — Gestão completa do Assistente v0.10.0

- Status: implementada e validada localmente; fluxos com provedores e WhatsApp real permanecem gates externos.
- Quartos: painel dos 42 quartos, contagem por situação, hóspedes, observação, atualização auditada e histórico recente.
- Comercial: modos desativado, teste por números autorizados e público persistidos na mesma configuração lida pelo bot.
- Catálogo: inventário de produtos reais vinculados, metadados e remoção por categoria; captura continua pelo compartilhamento de produto no WhatsApp Business.
- Backup/saúde: diagnóstico de banco, socket e autenticação; criação manual de ZIP verificado contendo banco, comprovantes e extratos, sem sessão ou segredo.
- Migração: configurações `capabilities.json` antigas recebem os novos metadados de disponibilidade sem perder operadores, pasta autorizada ou opções previamente habilitadas.
- Evidência parcial: teste de API atualizou quarto, hóspedes e observação e conferiu os 42 registros e histórico; testes de comercial, catálogo e backup permanecem na suíte migrada.
- Evidência: `go test -count=1 ./...`, `go vet ./...`, testes Node, build Vite e build Wails passaram; `Tino.exe` abriu responsivo com WebView2 ativo.
- SHA-256 local do `Tino.exe`: `B5EDDE0E7C1A50A2CCEC4C474F13D4E4F3CD4E60F811EE3F4A2A2CC265F46D9E`.
- Limite: a configuração comercial, o catálogo e os comandos foram validados em testes locais; mensagens reais, captura de produto e OmniBees exigem conta e provedor externos.
- Evidência de release: commit funcional `ca783ca` enviado à `main`; release `v0.10.0` publicada com UI e CLI auxiliar.

## Etapa 15 — Importação de caixa por PDF v0.11.0

- Status: implementada, validada e publicada; os dados conciliados de setembro também foram importados localmente.
- Escopo: seleção múltipla, leitura dos dois layouts recebidos, preview de saldo inicial/entradas/saídas/final, validação contábil, deduplicação por SHA-256 e data, armazenamento do original e confirmação pela UI.
- Importação real: 18 dos 24 relatórios foram gravados em `data/operations/hotel.db`; 6 permaneceram fora do caixa por divergência documental (04, 09, 10, 11, 12 e 13/09/2026).
- Evidência: a segunda leitura classificou os 18 como `IMPORTED` e manteve os 6 como `REVIEW`; `go test -count=1 ./...`, `go vet ./...`, testes Node e build Vite passaram; o build Wails 0.11.0 gerou `Tino.exe`, que iniciou com processo responsivo.
- SHA-256 local do `Tino.exe`: `A04C65673751D622FDB9704F3D47699AA1AEB765B15446E45C6D59DA6E60EF4F`.
- Evidência de release: commit funcional `8831b7c` enviado à `main`; release `v0.11.0` publicada com a interface e a CLI auxiliar.

## Etapa 16 — Dashboard, quartos e categorias OmniBees v0.11.1

- Status: implementada, validada e publicada.
- Dashboard: abre no mês corrente, seleciona o período importado automaticamente e calcula abertura/fechamento sem somar saldos diários repetidos.
- Quartos: o resumo enviado antes do PDF lista separadamente os números sujos/para limpar e limpos/desforrados.
- OmniBees: nomes equivalentes de categorias são normalizados; quando a mesma suíte aparece em mais de uma tarifa, o menor total positivo é preservado. Teste com três categorias confirma que todas chegam ao orçamento.
- Evidência: testes direcionados, `go test -count=1 ./...`, `go vet ./...`, testes Node e build Vite passaram; uma consulta real da OmniBees retornou cinco categorias para ocupação dupla e três para ocupação quádrupla; o build Wails 0.11.1 gerou `Tino.exe`, que iniciou responsivo.
- SHA-256 local do `Tino.exe`: `88CE704875611EA10B0EB6662477C5F54AEF93A2415E11D5BE669207779A3130`.
- Evidência de release: commit funcional `482b844` enviado à `main`; release `v0.11.1` publicada com a interface e a CLI auxiliar.

## Etapa 17 — Comandos em grupos e relatório mensal de caixa v0.11.2

- Status: implementada e validada localmente; entrega real das mensagens ainda depende do WhatsApp conectado.
- Bot: comandos enviados pelo titular da conta em grupos deixam de ser descartados; em grupos, terceiros continuam bloqueados salvo operadores explicitamente autorizados.
- Caixa: `relatorio caixa em pdf` sem data agora abrange o mês corrente até hoje, incluindo os caixas importados. Datas explícitas continuam gerando um dia ou intervalo específico.
- Relatório genérico: `relatorio em pdf` envia quartos e, em seguida, o caixa do mês corrente.
- Evidência: testes direcionados de filtro de grupo e intervalo mensal passaram; `go test -count=1 ./...`, `go vet ./...` e build Wails 0.11.2 passaram.
- SHA-256 local do `Tino.exe`: `14C0DD540C5CB462A894ED38D277A1933DA56D0C199581EBF2E316D98B44FA97`.
- Evidência de release: commit funcional `75202b3` enviado à `main`; release `v0.11.2` publicada com a interface e a CLI auxiliar.
- Limite: falta confirmar recebimento em conversa/grupo reais após a reabertura do executável.

## Etapa 18 — Paridade de categorias OmniBees v0.11.3

- Status: corrigida e validada contra consulta real da OmniBees.
- Consulta: 15/10/2026 a 18/10/2026, um quarto, dois adultos e nenhuma criança.
- Causa: o Tino aplicava um filtro local por capacidade e escondia quartos maiores que a OmniBees oferecia para a mesma ocupação.
- Resultado: as seis acomodações confirmadas na resposta real agora aparecem no orçamento, com identidade física e preço preservados.
- Evidência: teste ao vivo retornou Superluxo, Triplo Deluxe, Quádruplo Deluxe, Quádruplo Deluxe com vista mar, Triplo com varanda e Quádruplo com varanda; testes determinísticos cobrem a retenção das seis categorias.
- Evidência de build: `go test -count=1 ./...`, `go vet ./...` e Wails 0.11.3 passaram; SHA-256 do `Tino.exe`: `0F08F931647B4692C88B86737A0FEC73159446B8698E4D2A4CBF7331DC2E83E2`.
- Evidência de release: commit funcional `f8bed17` enviado à `main`; release `v0.11.3` publicada com a interface e a CLI auxiliar.

## Etapa 19 — Capacidade exata nos orçamentos v0.11.4

- Status: corrigida após esclarecimento da regra comercial.
- Regra: 1–2 hóspedes veem somente duplos, 3 somente triplos, 4 somente quádruplos e 5 somente família; todas as opções ainda precisam ter preço confirmado na OmniBees.
- Consulta real de 15/10/2026 a 18/10/2026: 2 pessoas retornaram apenas Superluxo dupla; 3 retornaram dois triplos; 4 retornaram três quádruplos; 5 não tinham preço disponível.
- Evidência: testes determinísticos cobrem cada capacidade e impedem regressão para quartos maiores.
- Evidência de build: `go test -count=1 ./...`, `go vet ./...` e Wails 0.11.4 passaram; SHA-256 do `Tino.exe`: `CB8B9407CE06F91293ABD159ED532D4468BA13B550AF6C20B4C6E79CEE65090B`.
- Evidência de release: commit funcional `d31a4ee` enviado à `main`; release `v0.11.4` publicada com a interface e a CLI auxiliar.

## Etapa 20 — Formatação monetária brasileira v0.11.5

- Status: corrigida e validada.
- Orçamentos passam a usar ponto para milhares e vírgula para centavos; por exemplo, `R$ 2.504,20`.
- Evidência: testes cobrem zero, centenas, milhares e milhões; consulta real de 15/10/2026 a 18/10/2026 exibiu `R$ 2.235,54`.
- Robustez: comandos de caixa passam a usar a data operacional do repositório, evitando divergência na virada do dia quando o fuso configurado difere do fuso do processo.
- Evidência de build: `go test -count=1 ./...`, `go vet ./...` e Wails 0.11.5 passaram; SHA-256 do `Tino.exe`: `B0B2B4C316296E495121A3FB8E330800A5E7D4C401BE06CF3CC1FF53294E415A`.
- Evidência de release: commit funcional `5a0da2d` enviado à `main`; release `v0.11.5` publicada com a interface e a CLI auxiliar.

## Etapa 21 — Reconhecimento semântico de categorias v0.11.6

- Status: corrigido e validado localmente e contra consulta real.
- Causa: nomes fora da lista textual fixa, embora contivessem capacidade e características válidas, não eram associados a nenhuma categoria.
- Correção: classificação por capacidade e atributos tolera variações de `Quarto`/`Suíte`/`Apartamento`, mantendo a regra de capacidade exata e escolhendo o menor total entre variações equivalentes.
- Evidência: testes cobrem Duplo Deluxe, Duplo Standard, Triplo Super Deluxe e Quádruplo com Vista para o Mar; consulta real continuou retornando a categoria dupla esperada com preço formatado.
- Evidência de build: `go test -count=1 ./...`, `go vet ./...` e Wails 0.11.6 passaram; SHA-256 do `Tino.exe`: `24319FB96930AD76D018D97CC2C7DD3D5B8078DEABB72E44F907B9AB8AF049E7`.
- Evidência de release: commit funcional `8a7279f` enviado à `main`; release `v0.11.6` publicada com a interface e a CLI auxiliar.

## Etapa 22 — Painel comercial web v0.16.0

- Status: implementação, infraestrutura, publicação web, executável e release concluídos.
- Painel: funil em oito etapas, busca, indicadores, detalhe dos dados coletados, suíte escolhida, pré-reserva, botões de pausar/retomar/assumir/reiniciar, falhas e histórico de comandos.
- Ponte: sincronização HTTPS de saída a cada cinco segundos; comandos com allowlist e confirmação; tokens distintos da ponte e do dashboard protegidos pelo Windows; SQLite local permanece autoridade.
- Observabilidade: falhas de OmniBees, IA, catálogo e Bitz entram em auditoria comum e são projetadas no D1 sem credenciais ou conteúdo integral da sessão.
- Cloudflare: Pages `https://tino-control.pages.dev`, Worker `https://tino-control-api.gadevs2020.workers.dev` e D1 `tino-control` publicados. Migração remota aplicada; segredos Worker configurados e rotacionados; CORS limitado ao Pages.
- Evidência: `go test -count=1 ./...`, `go vet ./...`, testes Node dos dois frontends, build Wails e auditorias npm passaram. O smoke remoto confirmou sincronização da ponte e autenticação do dashboard com credenciais distintas; o D1 registrou `hotel-paraiso-recepcao`, versão `0.16.0`.
- Executável: build Wails 0.16.0 passou, abriu responsivo e sincronizou a versão `0.16.0` no D1 remoto; SHA-256 final `D7A3245F169B590F2CFEF7FFE5E5893ED418B446DDB14F8DCE8A06B3493277D0`.
- Limite: o host de inspeção visual automatizada estava indisponível. A publicação e a estrutura foram verificadas por HTTP/build, mas a revisão pixel a pixel no navegador não foi comprovada nesta etapa.
- Evidência de release: commit funcional e de segurança `5089d04` enviado à branch `codex/native-ai-bot-recovery`; tag `v0.16.0` aponta para esse commit. Release republicada com os hashes locais conferidos nos dois assets em `https://github.com/gadevsbr/Tino/releases/tag/v0.16.0`.

## Etapa 23 — Login humano e configuração automática v0.16.1

- Status: implementação, migração D1, publicação Cloudflare e release Windows concluídas.
- Experiência: o painel web agora pede usuário e senha. No desktop, **Central de recursos > Painel web** pede as mesmas duas informações uma única vez; URL, identificador e sessão da ponte são definidos automaticamente, e a senha não é salva.
- Segurança: sessão humana assinada por 12 horas, sessão técnica da ponte por 90 dias, papéis separados e limite de oito tentativas por IP em 15 minutos. O token estático antigo do dashboard foi removido do Worker.
- Cloudflare: migração `0002_auth.sql` aplicada no D1, novos segredos armazenados pelo Worker, Pages e Worker republicados. Login real retornou a instância `hotel-paraiso-recepcao`; sessão da ponte foi rejeitada pelo dashboard com HTTP 401.
- Evidência: `go test -count=1 ./...`, `go vet ./...`, testes Node dos três pacotes e auditorias npm passaram; build Wails 0.16.1 passou, abriu responsivo e registrou `0.16.1` no D1 remoto.
- SHA-256 local: `Tino.exe` `D2CF32786E6E2DBB53C72C1C5AD47AB4EFCEB751D69746AB39341302B510D28D`; CLI `524B2B5002AD90598D48E70FAA84E0E0488BECC8E9121F021857013B4AC387B9`.
- Evidência de release: commit `92c4c0e` enviado à branch `codex/native-ai-bot-recovery`; tag `v0.16.1` aponta para esse commit e os hashes dos dois assets foram conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.16.1`.

## Etapa 24 — Correção do endpoint de login v0.16.2

- Status: causa identificada, correção publicada no Cloudflare Pages e fluxo real validado.
- Causa: o build de produção não recebia `VITE_API_URL` e usava caminho relativo; por isso o navegador enviava `POST /api/auth/login` ao Pages, que respondia HTTP 405.
- Correção: o Worker oficial passa a ser o endereço padrão compilado no frontend; `.env` continua podendo sobrescrevê-lo em desenvolvimento.
- Evidência web: o bundle canônico contém `tino-control-api.gadevs2020.workers.dev`; login real retornou usuário `proprietaria`, dashboard HTTP 200 e CORS `https://tino-control.pages.dev`.
- Evidência local: testes direcionados Go, `go vet`, teste e build web passaram; Wails 0.16.2 abriu responsivo. SHA-256: `Tino.exe` `5CF587DC2F45FBCE42BA6624BB709FC6EB41898C75AC136640A85BE52F83100B`; CLI `8B337037D66DC6AA2F052D278538E2F9274973FDDADA89445DD8C1A8A69477AE`.
- Evidência de release: commit `c029a04`, tag `v0.16.2` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.16.2`.

## Etapa 25 — Diagnóstico do CPF operacional Bitz v0.16.3

- Status: causa externa confirmada e cadastro corrigido pelo operador; diagnóstico do Tino aprimorado.
- Causa: o CPF operacional configurado havia sido apagado do Bitz. A pesquisa não preenchia `vueReserva.reserva.pessoa_id`, e o runner reduzia o timeout a `identity (browser_or_timeout)`.
- Correção: a etapa de identidade diferencia formulário, campo, pesquisa, CPF não resolvido e avanço; `cpf_not_resolved` vira a orientação direta para cadastrar o CPF no Bitz.
- Evidência externa: antes do cadastro, probe real sem salvamento reproduziu `identity (browser_or_timeout)` em 57 segundos; depois do cadastro, a identidade passou e o mesmo probe chegou a `rooms`. Ele não salvou reserva e parou porque a categoria de teste não foi confirmada para 01–05/12/2026.
- Evidência local: sintaxe Python, teste da mensagem, suíte Go completa, `go vet` e pacote Bitz passaram; runtime empacotado SHA-256 `2D614C6807F658D03FB96017B30E5452B24943DC46C31C557707F3BE08CAD88D`.
- Build Wails 0.16.3 abriu responsivo. SHA-256: `Tino.exe` `52AD7315E8A336E68CC67E833FBE25123577628D5C47B61B85EFED04464669CA`; CLI `8788EB5EB86013E7BE0FB9DB542C3893F7817490407803F60DD8F578E6C7ECAE`.
- Evidência de release: commit `c4cf4ed`, tag `v0.16.3` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.16.3`.

## Etapa 26 — Dados persistentes e snapshot fiel do painel v0.16.4

- Status: causa confirmada, correção local, Worker, Pages e release Windows publicados.
- Causa: o processo ativo era o `0.16.1` aberto em uma pasta temporária do navegador. A configuração antiga gravava sessão, chats e banco operacional ao lado do executável; cada download podia iniciar uma base diferente. O D1 também mantinha contatos ausentes nos snapshots seguintes.
- Correção: dados padrão passam a residir em `%APPDATA%\Tino\data`; caminhos relativos configurados explicitamente continuam compatíveis. A ponte substitui os contatos da instância a cada snapshot, removendo registros fantasmas.
- Migração: a sessão do processo temporário foi copiada para o diretório persistente, mantendo a origem intacta; `hotel.db`, `chats-default.db` e `sessions/default.db` passaram em `PRAGMA integrity_check`.
- Evidência remota: Worker `ab26cd55-7ddc-4a64-9122-d0f1a6c15382` publicado; o contato obsoleto foi removido pelo snapshot vazio e o novo executável registrou versão `0.16.4` no D1.
- Evidência local: `go test -count=1 ./...`, `go vet ./...`, testes Node do Worker e build Vite passaram. O Wails 0.16.4 abriu responsivo usando a configuração persistente.
- SHA-256 local: `Tino.exe` `52A3A45E8F7A0646E9E18622A76FC9ED6F50E1B532A40D27FDBC7495D6D03333`; CLI `3CCCFE7C09059A0DB561922A30B9DD305286758EDBCACE398FA9B78563D72CE3`.
- Limite: conversas antigas que nunca geraram estado em `commercial_contacts` não são reconstruídas por inferência; o painel passa a refletir corretamente os atendimentos processados pela base persistente a partir desta versão.
- Evidência de release: commit `aecf11a`, tag `v0.16.4` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.16.4`.

## Etapa 27 — Fechamento comercial com comprovante v0.17.0

- Status: implementado, validado e publicado.
- Fluxo: check-in, check-out, quartos, adultos, crianças/idades, orçamento, mensagens 1 e 2, categorias numeradas e mensagem 3 configurável na UI.
- Comprovante: após a mensagem 3, imagem ou PDF válido de até 15 MB é persistido localmente e encaminhado ao aprovador Bitz e operadores autorizados. A aprovação envia a mensagem final e o arquivo validado ao hóspede e remove o BLOB local.
- Contingência Bitz: falhas entram em `manual_review`; o hóspede recebe texto neutro e os operadores recebem contato, período, ocupação, categorias, código de aprovação e motivo técnico para conclusão manual.
- Evidência: testes novos cobrem ordem da coleta, terceira mensagem, estado de comprovante, persistência do PDF, envio do arquivo e aprovação de trabalho manual. `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram.
- Build: Wails 0.17.0 abriu responsivo, criou `commercial_payment_proofs` no banco real sem falha de integridade e sincronizou `0.17.0` no D1.
- SHA-256 local: `Tino.exe` `72661026F523D5AD568136B8DA62717421EA1A8E8D3536AD19755C81E301ACB9`; CLI `785132C01C3B0AA61A217EAEA48F8648824446D8D85E627F064BA3DD48A6BB24`.
- Limite: não foi criada pré-reserva real nem enviado comprovante real pelo WhatsApp nesta validação; esses dois efeitos externos exigem teste operacional controlado.
- Evidência de release: commit `1cbbac0`, tag `v0.17.0` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.0`.

## Etapa 28 — Ordem de escolha, comprovante e Bitz v0.17.1

- Status: correção implementada, validada e publicada.
- Causa: `AwaitingProof` e a mensagem 3 eram ativados no fim da consulta, enquanto a pré-reserva Bitz era iniciada na escolha da categoria. Isso invertia o fluxo operacional e o aviso manual não apresentava valores nem a situação do comprovante.
- Correção: o orçamento numerado inclui valores e recebe a escolha; somente a escolha final libera a mensagem 3. A pré-reserva e os avisos aos aprovadores só começam depois que o comprovante foi persistido e entregue a um operador.
- Aviso operacional: comprovante anexado, valor por quarto e valor total em reais acompanham o resumo. A contingência manual do Bitz usa o mesmo resumo completo.
- Evidência local: testes direcionados de comercial e WhatsApp passaram; `go test -count=1 ./...` e `go vet ./...` passaram.
- Build: testes e build React passaram; Wails 0.17.1 abriu responsivo e o banco persistente retornou `integrity=ok` com a tabela de comprovantes presente.
- SHA-256 local: `Tino.exe` `0884445DA323C16CA2BA514A4A3387CDD7AAF0ED68B154DDEC147CD95E210443`; CLI `1CCCFA2D5A50C6EA49FAF1436A80F65159C27CF64C0175864DD0999710DB78FB`.
- Evidência de release: commit `3ad9fed`, tag `v0.17.1` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.1`.

## Etapa 29 — Seleção de UH no Bitz v0.17.2

- Status: causa reproduzida no Bitz real; correção validada e publicada.
- Causa: categorias sem restrição local chegavam ao Scrapling como `allowed_rooms: [null]`; o Python tentava iterar o `null` e convertia a exceção em `rooms (browser_or_timeout)`. A leitura da tabela também podia ocorrer quando somente o cabeçalho estava visível.
- Correção: `null` passa a representar corretamente lista vazia, e o runner aguarda a primeira célula real de categoria antes de procurar a UH. Ausência real recebe diagnóstico específico de indisponibilidade.
- Evidência externa sem gravação: probe real de 20/11/2026 a 22/11/2026 para `triploDeluxe` chegou a `review` e retornou `verified_without_save`; nenhuma pré-reserva foi salva.
- Evidência local: sintaxe Python, `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram; Wails 0.17.2 abriu responsivo.
- SHA-256 local: `Tino.exe` `CC52EA5EC177D68AE6A9231AFFEC572B9E064A57CF2A8D47E95DB57649F60B5A`; CLI `0BC7355F954094BFE608CCA104D354361230D7FEDA7B1C349A075BE154C75915`.
- Evidência de release: commit `fbf45b3`, tag `v0.17.2` e hashes dos dois assets conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.2`.

## Etapa 30 — Atualização automática v0.17.3

- Status: implementado, validado de ponta a ponta e publicado.
- Fluxo: ao iniciar, consulta a última release estável, baixa o executável oficial em `%APPDATA%\Tino\data\updates`, valida URL, tamanho e SHA-256, fecha, troca o binário e reabre sem configuração manual.
- Segurança e recuperação: prereleases e drafts são ignorados; download divergente é apagado; falha de gravação restaura o executável anterior.
- Evidência local: testes do atualizador cobrem comparação semântica, download válido e rejeição de digest incorreto; `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram; Wails 0.17.3 abriu responsivo.
- A API do GitHub foi removida do fluxo depois de reproduzir limite público compartilhado; a descoberta usa `releases/latest` e o checksum é um asset pequeno da própria release.
- Evidência E2E: uma cópia de teste marcada `0.17.2` atualizou automaticamente para o hash oficial da `0.17.3`, substituiu o próprio arquivo e reabriu responsiva. Hash anterior `BC5A099A...`; posterior `CEE3578E70ACF83DCDB0EBD8E19503E344433D6DC2B3A40F544C89DBA9E11654`.
- SHA-256 final: `Tino.exe` `CEE3578E70ACF83DCDB0EBD8E19503E344433D6DC2B3A40F544C89DBA9E11654`; CLI `1B117260944A87D55BB71FF774A7D95E31DC5FD7CA5BA8C663F9996DAB4EC3D6`.
- Evidência de release: commit `956fcdb`, tag `v0.17.3` e assets `Tino.exe`, CLI e `Tino.exe.sha256` publicados em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.3`.
- O build passa a gerar `dist/Tino.exe.sha256` automaticamente para que releases futuras mantenham o contrato do atualizador.

## Etapa 31 — Comprovante sem looping e mensagem 4 v0.17.4

- Status: implementado e validado; release em preparação.
- Correção: eventos de imagem/PDF sem texto não voltam pelo ramo que repetia a mensagem 3. Depois do comprovante aceito, o hóspede recebe somente a confirmação de recebimento e o fluxo aguarda aprovação humana.
- Mensagem 4: novo campo na configuração comercial; somente `aprovar pre-reserva CODIGO` por operador autorizado libera o texto final e o comprovante validado ao hóspede.
- Evidência: regressões cobrem mídia vazia antes e depois da confirmação do comprovante, preferência da mensagem 4 e preservação da configuração; `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram. Wails 0.17.4 abriu responsivo e o checksum automático conferiu.
- SHA-256 local: `Tino.exe` `8E1A370E6AB1CA1AF4F852C93DD23A433758C059AA59A0E8E70FA5128453E715`; CLI `5206CB6EAC31761B29A6D0B6487C669EF17FCC7F36F2CF96E89EDCBB94CF874E`.
- Evidência E2E do atualizador: com outras instâncias encerradas, uma cópia marcada `0.17.3` baixou a release, substituiu o próprio executável pelo hash oficial `8E1A370E...` da `0.17.4` e reabriu. O teste opcional `TINO_LIVE_UPDATE=1` também validou download e checksum reais.
- Evidência de release: tag `v0.17.4` com executável, CLI e checksum publicada em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.4`.

## Etapa 32 — Comprovante da simulação para o aprovador v0.17.5

- Status: implementado e validado localmente; release em andamento.
- Causa: texto de `testar atendimento` usava `operator-test:TELEFONE`, mas mídia do mesmo operador seguia o ramo administrativo. Além disso, o envio aceitava sucesso de qualquer operador autorizado mesmo se o aprovador configurado não recebesse.
- Correção: imagem/PDF reconhece a sessão comercial simulada e preserva o telefone real no resumo. O aprovador configurado é o único destino obrigatório; fallback para operadores existe apenas sem aprovador.
- Evidência: testes direcionados dos pacotes `whatsapp`, `commercial` e `tino-modern`, `go test -count=1 ./...`, `go vet ./...`, testes e build do frontend e `git diff --check` passaram.
- Build Windows `0.17.5` abriu e permaneceu responsivo; SHA-256 `F1622C931550763F29D83E541011DC89150DD75CBF4A82DD97FFAB9F7C141002`, igual ao checksum gerado.
- Limite da validação: não foi enviado um comprovante real pelo WhatsApp para evitar disparo operacional; a entrega externa ao aprovador ainda requer confirmação no uso real.
- Evidência de release: tag `v0.17.5` aponta para `cdb8f52`; executável, CLI e checksum foram publicados e os hashes remotos conferem em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.5`.

## Etapa 33 — Ciclo automático de hospedagem v0.17.6

- Status: implementado e validado localmente; release em andamento.
- Entrada pelo WhatsApp agora coleta hóspedes e data de saída antes de alterar o quarto; o fluxo guiado continua no próximo quarto depois da data. A tela de quartos também exige a data ao selecionar Entrada.
- Uma agenda SQLite por quarto sobrevive a reinícios. No dia seguinte à entrada muda para manutenção de limpeza (laranja); na saída, às 12h no fuso do hotel, muda para saída (magenta).
- Alterações manuais para outro status e atualizações em lote removem a agenda anterior, evitando que o agendador reverta uma decisão do operador.
- Evidência: testes direcionados de repositório, comandos WhatsApp, agendador e tela/backend, `go test -count=1 ./...`, `go vet ./...`, testes e build React e `git diff --check` passaram.
- Build Windows `0.17.6` abriu responsivo; SHA-256 `EB6C023B4528CC4DE5635F991299F30D12E26500DDF7CEDDA1A01EED9A98C5B7`, igual ao checksum gerado.
- Evidência de release: tag `v0.17.6` aponta para `8c9b8d4`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.6`.

## Etapa 34 — Confirmação humana de check-in às 15h v0.17.7

- Status: implementado e validado localmente; release em andamento.
- A tela de quartos define um WhatsApp responsável, obrigatoriamente já cadastrado como operador autorizado.
- Às 15h, o Tino envia uma lista das entradas sem confirmação com os comandos `checkin sim QUARTO` e `checkin nao QUARTO`. O aviso só é marcado depois da entrega ao WhatsApp e não se repete no mesmo dia.
- Apenas `sim` libera as transições automáticas para limpeza e saída. `não` mantém o quarto amarelo e permite uma nova consulta no próximo dia; sem resposta, nenhuma transição é aplicada.
- Evidência: persistência, horário, deduplicação diária, bloqueio sem confirmação e comandos positivo/negativo, `go test -count=1 ./...`, `go vet ./...`, testes e build React e `git diff --check` passaram. O primeiro teste completo teve um timeout isolado do navegador Bitz; o teste afetado e a suíte inteira passaram na repetição.
- Build Windows `0.17.7` abriu responsivo; SHA-256 `B8F9A8B71F8CAC94B5CE4E067FA979F0CE5B0306CF5FB131014E5BDEC8D26CD1`, igual ao checksum gerado.
- Evidência de release: tag `v0.17.7` aponta para `4fcfc66`; executável, CLI e checksum foram publicados e os hashes remotos conferem em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.7`.

## Etapa 35 — Redução de escritas D1 v0.17.8

- Status: implementado, validado no D1 remoto, publicado no Cloudflare e distribuído na release Windows.
- Causa confirmada no D1 remoto: apenas 1 instância, 3 contatos, 96 falhas, 1 comando e 106 KB, mas o sync de 5 segundos executava `DELETE` e reinserção integral dos contatos em todo ciclo.
- Correção: SHA-256 identifica snapshots idênticos; contatos/falhas só escrevem quando mudam. O heartbeat da instância grava uma vez por minuto, enquanto comandos continuam consultados a cada cinco segundos. O painel tolera 90 segundos para indicar online.
- Compatibilidade: o Worker calcula o hash para o desktop 0.17.7 e versões sem `snapshotHash`; o desktop 0.17.8 envia o hash pronto.
- Evidência local: testes Worker e painel, fallback legado, plano de sincronização, cliente Go, build Pages, migrações D1 locais, `go test -count=1 ./...`, `go vet ./...` e `git diff --check` passaram.
- Evidência remota: migração `0003_snapshot_hash.sql`, Worker `e1c4affe-1a2e-4a00-9516-5af10e39e96f` e Pages foram publicados; API e painel responderam HTTP 200.
- Prova em repouso: tanto o cliente legado `0.17.7` quanto o novo `0.17.8` mantiveram `last_seen`, SHA-256, 3 contatos e 96 falhas idênticos durante 12 segundos, cobrindo mais de dois ciclos de cinco segundos sem regravação.
- Build Windows `0.17.8` abriu responsivo e sincronizou a versão no D1; SHA-256 `EADBA3301A3711465B5313E27205B771C2F604136464E4BE79527DC811675191`, igual ao checksum gerado. CLI SHA-256 `51856D8F2CD4467A62D8157AD9BA7355FD775952B2DB2DF025EAC4A56E25813C`.
- Estimativa em repouso: cerca de 1.440 linhas gravadas por dia para heartbeat, mais mudanças reais, em vez de 17.280 sincronizações integrais; o contador já consumido no dia não retrocede e as métricas do provedor podem ter atraso.
- Evidência de release: tag `v0.17.8` aponta para `690b3e6`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.8`.

## Etapa 36 — Categorias internas OmniBees v0.17.9

- Status: causa reproduzida, correção validada, build Windows e release concluídos.
- Causa: em algumas ocupações solo/duplas, a OmniBees retorna o cartão físico Triplo como a opção interna e omite o Duplo. O Tino exigia Duplo e descartava uma categoria disponível.
- Correção: a Suíte interna prefere Duplo quando existe e usa Triplo somente quando Duplo está ausente. As demais categorias preservam a capacidade comercial definida e não promovem Quádruplo desnecessariamente.
- Evidência real: a busca de 15/01/2027 a 21/01/2027 para 1 adulto passou de 3 para 4 categorias e recuperou `Suíte interna: R$ 3.425,16`; nenhuma tarifa foi estimada localmente.
- Evidência automatizada: testes cobrem fallback, preferência pela menor categoria e integração dos pacotes OmniBees, app, comercial e WhatsApp.
- Evidência completa: `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram. O Tino 0.17.9 abriu responsivo.
- SHA-256 local: `Tino.exe` `7E0E4C76142F3CCC42FC6939817A69C600593ACDFA9DF463ECBA8ED17A61B427`; CLI `72F47F62D7312797901685B3BE545A06E2BA47245376754F5227A239B2765AD6`.
- Evidência de release: tag `v0.17.9` aponta para `13c87ae`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.9`.

## Etapa 37 — Matriz de capacidade OmniBees v0.17.10

- Status: regra reproduzida no link real, corrigida, validada e publicada.
- Causa: Superluxo e Deluxe frente-mar estavam colapsados no mesmo slot. Para ocupações de até 3 pessoas, o Tino procurava Superluxo e descartava o cartão físico `quadruploVista`, embora a Deluxe frente-mar comporte até 4.
- Correção: capacidades explícitas por categoria: Superluxo 1–2; Interna Duplo 1–2 e Triplo 3; Varanda e Deluxe Varanda Triplo 1–3 e Quádruplo 4; Deluxe frente-mar 1–4; Família Deluxe 5.
- Evidência real: no link de 21/11/2026 a 22/11/2026 para 2 adultos, a Deluxe frente-mar foi recuperada por `R$ 716,17`, junto das tarifas literais de `R$ 605,42` e `R$ 494,67`.
- Evidência automatizada: a matriz cobre ocupações de 1 a 5 e os testes integrados de OmniBees, app, comercial e WhatsApp passaram.
- Evidência completa: `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram. O Tino 0.17.10 abriu responsivo.
- SHA-256 local: `Tino.exe` `16938044F0CEDA8721604314E8FD21DBD2AA09A60281851E85645CE558133B08`; CLI `68B068B8E59407B919249EB27668C2212F84ADA50A8F1D8E54AF242AD9E71CBD`.
- Evidência de release: tag `v0.17.10` aponta para `357ac11`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.10`.

## Etapa 38 — Fallback progressivo de categorias v0.17.11

- Status: implementado, validado, compilado e publicado.
- Regra: para 1–2 hóspedes, cada categoria tenta Duplo, Triplo e Quádruplo; para 3, tenta Triplo e Quádruplo; para 4, usa Quádruplo. Exibe somente o menor tamanho disponível por categoria.
- Integração: os novos `SourceKey` de Duplo/Triplo/Quádruplo foram incluídos no inventário configurável e na tradução de categoria física do Bitz.
- Evidência automatizada: regressões cobrem preferência do menor tamanho, fallback até Quádruplo, matriz de 1 a 5, OmniBees, quartos, Bitz, app, comercial e WhatsApp.
- Evidência real: o link de 21/11/2026 a 22/11/2026 para 2 adultos retornou frente-mar, Deluxe varanda e varanda com os valores literais atuais da OmniBees; nenhuma tarifa foi estimada.
- Evidência completa: `go test -count=1 ./...`, `go vet ./...`, testes e build React passaram. O Tino 0.17.11 abriu responsivo.
- SHA-256 local: `Tino.exe` `E4E0007C4552C6E5461A50A817A21D1167E618C581FB028441F2214DCAE3B9BE`; CLI `CF3DBDEA15C16174DB0DA30DDF30E6131E66EABCDC10E3D77B04CE6AADE8A705`.
- Evidência de release: tag `v0.17.11` aponta para `5c7b541`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.11`.

## Etapa 39 — Família Deluxe como fallback v0.17.12

- Status: implementado, validado e compilado; release em andamento.
- Regra: para 4 hóspedes, Família Deluxe aparece somente quando a OmniBees não retornar nenhuma categoria Quádrupla. Com qualquer Quádruplo disponível, Família permanece oculto.
- Evidência automatizada: regressão direcionada cobre os dois lados da regra; testes dos pacotes OmniBees, app, comercial, WhatsApp e Bitz, suíte Go serial completa, `go vet ./...`, testes e build React e `git diff --check` passaram. Em paralelo, o teste de navegador Bitz excedeu o timeout; isolado e na suíte serial, passou.
- Build Windows `0.17.12` abriu responsivo. SHA-256: `Tino.exe` `5D67A0E585D70E009735C7F10CBDC557719C5A4FBE585798E4B578A02427F037`; CLI `EBC4226490ADBDDDBE9919309091DC5FE2FBC231E9C12609DE247AEF0B18C6B7`.
- Limite: não foi fornecido um período real em que Família esteja disponível e todos os Quádruplos ausentes; a regra foi comprovada com respostas determinísticas do seletor.
- Evidência de release: tag `v0.17.12` aponta para `d7e6c09`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.17.12`.

## Etapa 40 — Observabilidade operacional v0.18.0

- Status: implementado, validado, publicado no Cloudflare e distribuído na release Windows.
- O painel ganhou **Saúde operacional** com WhatsApp, OmniBees, Bitz, última sincronização, atendimentos travados, aprovações, comprovantes, backups e erros acionáveis.
- Privacidade: somente estados, contagens e datas entram no snapshot; credenciais, sessão WhatsApp, comprovantes e arquivos continuam locais.
- Evidência local: `go test -count=1 -p 1 ./...`, `go vet ./...`, testes e builds dos dois frontends, sete testes do Worker, migração D1 local, dry-run do Worker e `git diff --check` passaram. A inspeção visual automatizada local ficou indisponível e não foi contabilizada como concluída.
- Evidência remota: migração `0004_operational_health.sql`, Worker `007e3f01-3040-4fe1-bc71-3bfebeb649e4` e Pages foram publicados. Painel respondeu HTTP 200 e API sem sessão respondeu HTTP 401.
- Evidência real: o desktop 0.18.0 sincronizou WhatsApp `ok`, OmniBees `ok`, Bitz `ok`, 3 aprovações, 1 comprovante pendente, 9 backups e 4 erros acionáveis no D1.
- Build Windows `0.18.0` abriu responsivo. SHA-256: `Tino.exe` `750F4B0B59058163BCC981BA4575929CA415A2CB2D8E8CAEEB1649CFD1EA0378`; CLI `39E38719E3020C354169534E445E68F4076F19DDDA6844E0703930EE0D1017E0`.
- Evidência de release: tag `v0.18.0` aponta para `8a35bf8`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.18.0`.

## Etapa 41 — Paginação e conclusão de atendimento v0.18.1

- Status: implementado, validado, publicado no Cloudflare e distribuído na release Windows.
- A aba **Falhas** exibe 20 registros por página, com total, página atual e controles anterior/próxima.
- Na etapa **Humano**, o painel troca a ação redundante de assumir por **Concluir atendimento**. O comando é auditado, executado no desktop e remove o contato do funil; uma mensagem futura inicia atendimento novo.
- Evidência local: regressões de paginação e conclusão, `go test -count=1 -p 1 ./...`, `go vet ./...`, testes e builds dos dois frontends, oito testes do Worker, dry-run e `git diff --check` passaram.
- Evidência remota: Worker `e015bcfe-9d9d-4112-8abc-b45d65dc5307` e Pages `5afa5670.tino-control.pages.dev` foram publicados; produção respondeu HTTP 200 e o bundle contém paginação e **Concluir atendimento**.
- Build Windows `0.18.1` abriu responsivo. SHA-256: `Tino.exe` `F43C04DDBD17D84542E386DA58F514658A2DD113063643ED5DC1BEDE2CF17B54`; CLI `24549257CC642E52E4F4088606D16E168B4A44A7EE8616C0C2214DE66BC83671`.
- Evidência de release: tag `v0.18.1` aponta para `2c3343b`; executável, CLI e checksum foram publicados com hashes remotos conferidos em `https://github.com/gadevsbr/Tino/releases/tag/v0.18.1`.
- Limite: a conclusão não foi disparada contra um contato real para não remover um atendimento ativo sem escolha explícita do operador.
# Etapa 46 — Caixa privada, link OmniBees e encerramento no painel v0.18.13

- A caixa de conversas aceita somente contatos privados (`s.whatsapp.net` e `lid`); grupos, Status, canais/newsletters e mensagens de protocolo sem conteúdo ficam fora da listagem e do cache de mídia.
- O parser de links OmniBees extrai desconto apenas do sufixo explícito após o URL. Idades codificadas, como `ag=15%3B4`, não são mais interpretadas como `15%` de desconto.
- O painel web exibe em qualquer etapa a ação **Encerrar e excluir da fila**, com confirmação; o comando `complete` remove o estado comercial local e o próximo snapshot retira o contato do KDS/funil.
- Verificação: testes de `internal/chat`, `internal/assistente/commands`, `cmd/tino-modern`, painel web e Worker aprovados; painel publicado no projeto Pages `tino-control`; desktop 0.18.13 compilado e aberto.
- Correção operacional posterior: o Pages novo havia sido publicado sem o Worker correspondente, portanto a API de produção antiga não registrava a ação `complete`. Worker `tino-control-api` publicado após `wrangler deploy --dry-run`, versão `40ec2dd2-d0b3-4ea1-b266-a807180ba86a`.
# Etapa 47 — Aviso real de baixa disponibilidade OmniBees v0.18.14

- O parser extrai exclusivamente o conteúdo visível de `span.room_left` dentro do bloco da acomodação correspondente.
- O aviso validado acompanha a categoria e aparece tanto no orçamento formatado quanto na lista de escolha, cobrindo consultas iniciadas por texto e por link.
- Ausência de `room_left` não produz urgência artificial; elementos ocultos são ignorados.
- Validação ao vivo em 30/12/2026–03/01/2027 confirmou `Só existe 1 quarto disponível` na Suíte Superluxo; testes de OmniBees, comercial, app e WhatsApp aprovados.
