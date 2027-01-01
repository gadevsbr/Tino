# Tino

Aplicação desktop Windows com interface moderna React/Wails que mantém uma sessão WhatsApp Multi-Device com `whatsmeow`, apresenta conversas e histórico local, audita contatos/grupos, processa notificações consentidas e responde mensagens por regras declarativas. Uma CLI auxiliar também acompanha o projeto.

A interface utiliza identidade visual própria, navegação lateral, cards responsivos, ícones Lucide, estados operacionais visíveis e ícone incorporado ao executável. O React é embarcado no `Tino.exe`; nenhum servidor web precisa permanecer ativo.

> `whatsmeow` não usa MTProto. MTProto é do Telegram; o WhatsApp Multi-Device usa Noise e protocolos próprios. O projeto também não implementa aquecimento artificial de conta nem atrasos para imitar pessoas ou contornar controles. Os intervalos existem como limitação operacional explícita e não garantem aceitação pela plataforma.

## Requisitos e limites

- Go 1.26 e Node.js apenas para desenvolvimento, ou o executável pronto em `dist/`.
- Microsoft WebView2 Runtime, já presente por padrão no Windows 11 e na maioria das instalações atuais do Windows 10.
- Uma conta autorizada e uso em conformidade com os termos do WhatsApp e a legislação aplicável.
- O contato precisa ter consentido; o CSV exige `consent=true`.
- `whatsmeow` é um cliente não oficial. Para campanhas e uso empresarial em produção, prefira a WhatsApp Business Platform oficial.
- A exportação individual contém o cache de contatos sincronizado localmente, não um histórico completo de conversas.

## Estrutura

```text
cmd/tino-modern/    aplicação Wails, ponte Go e frontend React
cmd/tino-ui/        interface Win32 anterior mantida como referência temporária
cmd/tino/           CLI auxiliar
internal/session/   sessão SQLite, reconexão e QR
internal/audit/     coleta e exportação JSON/CSV
internal/batch/     leitura CSV, limites e envio sequencial
internal/chat/      histórico local e consultas de conversas
internal/flow/      roteamento de mensagens por templates
internal/assistente/ domínio operacional migrado: hotel, caixa e comercial
config/             configuração e regras de exemplo
scripts/            build reproduzível do executável
project-memory/     decisões e evidências curtas
```

## Uso

```powershell
go test ./...
.\scripts\build.ps1 -Version 0.32.10
.\dist\Tino.exe

# CLI auxiliar
.\dist\tino-cli-windows-amd64.exe login
.\dist\tino-cli-windows-amd64.exe status
```

No aplicativo desktop, o QR aparece na home somente durante o pareamento. Após autenticar, a mesma área exibe a lista de chats, pesquisa, histórico e resposta manual. A sessão e o histórico ficam em `data/`, excluídos do Git. Exportações com dados pessoais ficam em `exports/`, também excluídas.

Na v0.15.16, por configuração de apresentação solicitada, a área de Conversas autenticada mostra “Não foi possível carregar as mensagens” e não monta lista/histórico/compositor. A sincronização e o bot continuam ativos. Essa mensagem é visual e não representa uma falha real nem uma proteção por senha; dados locais são preservados.

O estado **conectada e autenticada** somente é exibido depois que o WhatsApp confirma a autenticação da sessão. Se o aparelho não listar o Tino em **Dispositivos conectados**, use **Gerar novo QR Code** (ou **Trocar conta**) para remover apenas as credenciais locais e fazer um novo pareamento; o histórico local é preservado.

O Tino armazena as novas mensagens localmente e importa os blocos de histórico recebidos durante a sincronização. A quantidade de mensagens antigas disponibilizada é controlada pelo WhatsApp; portanto, o aplicativo não garante recuperar todo o passado existente no celular.

## CSV de notificações

O importador aceita listas simples contendo somente `telefone`, inclusive arquivos UTF-8 com BOM e valores como `"+5511999999999"`. Também reconhece os cabeçalhos `phone`, `celular`, `whatsapp`, `numero` e `numero_telefone`, com separador vírgula, ponto e vírgula ou tabulação.

Quando o CSV não contém `message`/`mensagem`, a mensagem é preenchida na própria interface. Quando não contém `consent`/`consentimento`, o envio exige uma confirmação explícita de que os contatos autorizaram a comunicação. O telefone deve incluir DDI.

## Flow Builder visual

Na aba **Flow Builder**, use **Nova regra** para definir a condição e a resposta sem editar arquivos. As regras podem ser editadas, excluídas e movidas para cima ou para baixo; a primeira correspondência vence. O simulador mostra a resposta antes da ativação. A resposta padrão é usada quando nenhuma regra combina.

O fluxo continua persistido em YAML para portabilidade e backup, mas o arquivo não precisa ser manipulado manualmente. Atendimento e comandos gerais funcionam apenas em mensagens privadas. Em grupos, somente pedidos de relatórios de quartos e caixa enviados pelo titular ou operadores autorizados são processados; outras mensagens são ignoradas. Texto manual da UI e outros documentos também são bloqueados para grupos. O resumo escrito dos quartos acompanha seu PDF; falhas não geram respostas de erro no grupo.

## Inteligência Artificial no atendimento

A IA participa automaticamente do atendimento comercial: reformula perguntas e entende frases como “para 01”, “somos um casal”, “minha filha tem três anos” e a escolha da suíte pelo nome. Coleta uma informação por vez; datas, ocupação, preços e categorias continuam validados localmente. Falhas do provedor mantêm as perguntas e validações locais.

A IA é operada pela interface, sem editar arquivos. Em **Conversas**, o botão de brilho gera uma sugestão para a última mensagem recebida; revise o texto e clique em enviar. Grupos não recebem sugestões.

Em **Central de recursos > Inteligência Artificial**, consulte a conexão, o contador de interações e teste uma frase sobre quartos sem enviar ao WhatsApp ou criar reservas. Nesta máquina, o serviço Cloudflare já foi provisionado e a chave está salva com proteção do Windows. Uma instalação em outro computador exige conectar o serviço pela mesma tela; chaves não acompanham releases nem código-fonte.

O Worker em `workers/tino-ai` usa Llama 3.3 70B FP8 Fast com JSON estruturado em `/conversation` e Llama 3.1 8B FP8 nas sugestões em `/reply`, com autenticação e limites de chamadas e tamanho. No atendimento automático, mensagens do hóspede e contexto mínimo da etapa são enviados ao Cloudflare, sujeitos aos limites e custos da conta. Chaves, comandos administrativos e bases completas não são enviados.

No Flow Builder ativado, regras explícitas têm prioridade, depois a IA, depois a resposta padrão se a IA falhar. No comercial, a IA interpreta e redige; o motor mantém comandos de operadores, pausas humanas, cotações, criação no Bitz e aprovação. Preços e listas de suítes permanecem literais; áudio continua com encaminhamento humano. A fila por conversa evita bloquear o processamento de eventos do WhatsApp.

O aplicativo mantém os dados e configurações padrão em `%APPDATA%\Tino\data`, independentemente da pasta do executável. A conexão do WhatsApp e o carregamento do motor de comandos aparecem separadamente na interface.

Ao abrir, o Tino consulta a release estável oficial no GitHub. Quando existe versão nova, baixa `Tino.exe` em segundo plano, confere tamanho e SHA-256 publicados, fecha, substitui o executável atual e reabre automaticamente. Falha de rede, permissão ou integridade mantém a versão instalada sem sobrescrevê-la.

## Central de recursos

A tela **Central de recursos** permite ativar ou desativar módulos disponíveis, preparar permissões por perfil e escolher uma pasta explicitamente autorizada. As configurações ficam em `data/capabilities.json`, fora do Git. Recursos desativados são recusados também pelo backend, não apenas ocultados visualmente.

As funções operacionais do Assistente Paraíso estão integradas ao banco e à sessão do Tino. A configuração de perfis é a fundação da autorização; ela ainda não substitui autenticação local por usuário.

O núcleo operacional do Assistente já está anexado à mesma sessão WhatsApp do Tino. Cadastre telefones com DDI em **Central de recursos > Operadores do WhatsApp**. Os cards especializados continuam como planejados enquanto as respectivas telas e os controles seletivos não estiverem concluídos; veja [`docs/OPERATIONS_INTEGRATION_SPEC.md`](docs/OPERATIONS_INTEGRATION_SPEC.md).

Em **Operação financeira**, o dashboard consulta dia, sete dias, mês ou intervalo personalizado. A mesma área salva e compartilha PDFs de quartos, caixa e vales, apresenta os comprovantes originais e lista semanas de extratos e vales por funcionário.

Em **Gestão Assistente**, o operador administra os 42 quartos, histórico e ocupação; liga o atendimento comercial nos modos desativado, teste ou público; consulta e remove vínculos do catálogo; e executa backups verificados com diagnóstico do banco e WhatsApp.

Ao registrar um quarto como **Entrada**, o WhatsApp pergunta a data de saída e a interface exige o mesmo campo. Às 15h da entrada, o operador definido na tela de quartos recebe uma confirmação e responde `checkin sim 101` ou `checkin nao 101`. Somente o check-in confirmado libera a agenda: no dia seguinte à entrada o Tino muda o quarto para **Manutenção de limpeza** (laranja) e, na data de saída, muda para **Saída** (magenta) às 12h. Sem confirmação, permanece amarelo e o operador é consultado novamente no próximo dia. Uma alteração manual cancela a agenda anterior para não sobrescrever a decisão humana.

Cada quarto pode receber uma categoria física do Bitz na tela de quartos. Durante a pré-reserva, o Tino cruza a categoria configurada com as UHs que o Bitz apresenta para o período, exclui quartos `INTERDITADO` e evita reutilizar a mesma UH. Categorias ainda não configuradas mantêm o comportamento anterior até o inventário ser classificado na UI.

Durante **testar atendimento**, comandos administrativos como `menu`, `status` e `caixa` encerram somente a simulação daquele operador e voltam ao motor operacional. Números, datas e controles do orçamento continuam na simulação.

O atendimento comercial começa com uma triagem na primeira mensagem ou após 24 horas sem interação. Outros assuntos pausam o bot e mantêm a conversa não lida. O orçamento coleta check-in, check-out, quartos, adultos e crianças, nessa ordem; para crianças, também coleta as idades exigidas pela OmniBees. O próprio orçamento apresenta as categorias numeradas com seus valores em reais para escolha. Depois seguem as mensagens 1 e 2 configuradas em **Gestão Assistente > Comercial**.

As categorias seguem a disponibilidade real e escolhem o menor tamanho compatível retornado pela OmniBees: para 1–2 hóspedes, Duplo, depois Triplo e por fim Quádruplo; para 3, Triplo e depois Quádruplo; para 4, Quádruplo. A cascata vale separadamente para Interna, Varanda, Deluxe Varanda e Deluxe frente-mar. Superluxo permanece limitado a 2. Para 4 hóspedes, Família Deluxe aparece somente quando nenhum Quádruplo estiver disponível; para 5, continua sendo a categoria própria. Somente uma opção por categoria comercial é apresentada.

Somente depois da escolha de todas as categorias o Tino envia a mensagem 3. A criação no Bitz e o pedido ao aprovador aguardam uma imagem ou PDF válido de até 15 MB. O comprovante fica no banco local, segue anexado aos operadores com período, ocupação, valores por quarto e valor total e, após a aprovação, acompanha a confirmação enviada ao hóspede. Se a automação do Bitz falhar, o hóspede recebe apenas uma resposta operacional neutra; os operadores recebem os mesmos dados, a confirmação de comprovante recebido e o motivo técnico para concluir manualmente.

Ao receber o comprovante, o Tino confirma uma única vez e aguarda a decisão humana sem repetir a mensagem 3. A mensagem 4, configurada na mesma tela comercial, é enviada somente depois que um operador autorizado aprova a pré-reserva pelo código.

O comprovante e o resumo seguem para o WhatsApp aprovador configurado no Bitz. Operadores comuns não recebem essa mídia quando existe aprovador definido. Durante `testar atendimento`, imagens e PDFs usam a mesma sessão comercial simulada em vez de cair no fluxo administrativo do operador.

Mensagens de áudio de hóspedes são encaminhadas diretamente para atendimento humano e deixam a conversa não lida; o bot não tenta interpretar o conteúdo enquanto a transcrição não estiver disponível. Depois de criar uma pré-reserva, o aviso ao aprovador inclui WhatsApp do hóspede, período e ocupação/categoria de cada quarto.

As respostas automáticas comerciais exibem presença de digitação e aguardam três segundos antes do envio. Cada conversa possui uma fila FIFO independente, permitindo atender hóspedes diferentes em paralelo sem inverter mensagens do mesmo contato. O identificador de cada mensagem é reivindicado no banco antes do processamento, impedindo reexecução após reentrega do WhatsApp ou reinício do Tino.

Em **Integração Bitz**, acessível diretamente pelo menu lateral, o operador configura o usuário, a senha protegida pelo Windows, o CPF operacional, o WhatsApp aprovador e a mensagem final. Após a escolha de uma categoria para cada quarto, o Tino cria uma única pré-reserva idempotente, avisa o aprovador e só responde ao hóspede depois do comando `aprovar pre-reserva CODIGO`. O teste de acesso apenas autentica e não cria reserva.

O fluxo real usa Scrapling empacotado no `Tino.exe`. Para validar todas as telas sem salvar, use `scripts/test-bitz.ps1` com datas e categorias físicas. `scripts/test-bitz-live.ps1` exige confirmação explícita porque cria uma pré-reserva real.

## Boletos a pagar

Em **Operação financeira > Boletos a pagar**, cadastre descrição, valor e vencimento. Configure o WhatsApp com DDI, antecedência e horário e ative os lembretes. O Tino envia um aviso diário por boleto desde a antecedência até ser marcado pago ou cancelado, incluindo os dias de atraso. Precisa permanecer aberto e conectado ao WhatsApp; tenta novamente ao reconectar e recupera avisos do dia ao abrir após o horário.

Comandos administrativos: `boletos`, `boleto 20/10/2026 150,00 | Energia`, `boleto pago 1`, `cancelar boleto 1`, `lembretes boletos TELEFONE 3 09:00` e `lembretes boletos desativar`. A baixa é apenas um registro; não paga o boleto nem movimenta o caixa. Cadastro por PDF/foto não está incluído nesta etapa.

## Importação de caixa por PDF

Na aba **Importar caixa**, vários relatórios diários podem ser selecionados de uma vez. Antes da gravação, o Tino extrai saldo inicial, entradas, saídas e saldo final, confere a equação contábil, bloqueia datas duplicadas e mantém divergências separadas para revisão. Os originais aceitos ficam preservados em `data/operations/caixa-importados/` e são identificados por SHA-256.

O dashboard abre no mês corrente e, após uma importação, passa automaticamente ao intervalo importado. Em períodos com vários dias, o saldo inicial é o do primeiro dia e o saldo consolidado é o fechamento do último dia, sem somar saldos de abertura repetidamente.

## Evidência de entrega

O comando `relatorio em pdf` envia uma mensagem com os números dos quartos sujos, desforrados, de entrada, de saída e de saída e entrada, seguida dos PDFs de quartos e caixa. Cada situação permanece separada conforme o status registrado.

Build e testes locais validam apenas código/artefato. Pareamento QR, estabilidade prolongada, entrega real, políticas do provedor e comportamento em uma máquina Windows diferente exigem validação externa separada.

## Painel comercial web

O painel publicado em `https://tino-control.pages.dev` apresenta o funil comercial em oito etapas, os dados coletados, falhas de OmniBees, catálogo, IA e Bitz e o histórico de comandos. Pausar, retomar, assumir ou reiniciar um orçamento cria um comando auditado; a ação só aparece como executada depois da confirmação do Tino.

Atendimentos na etapa **Humano** podem ser concluídos pelo painel. A conclusão remove o contato do funil somente depois da confirmação do desktop; uma nova mensagem desse contato abre um atendimento novo. A aba **Falhas** mostra 20 registros por página.

Em **Saúde operacional**, a dona acompanha sem acesso técnico: autenticação do WhatsApp, resultado mais recente da OmniBees e do Bitz, última sincronização, atendimentos sem avanço há mais de uma hora, reservas aguardando aprovação, comprovantes pendentes, backups realizados e erros das últimas 24 horas. O painel mostra o resultado da última operação real; ele não cria reservas nem consultas artificiais apenas para testar integrações.

O desktop permanece como autoridade operacional e abre apenas conexões HTTPS de saída. Em **Central de recursos > Painel web**, basta entrar com o mesmo usuário e senha do painel; endereço, instalação e sessão da ponte são configurados automaticamente. A senha não é salva, e a sessão técnica fica protegida pelo Windows em `data/control-panel.json`; sessão WhatsApp, credenciais do Bitz e arquivos não são enviados ao Cloudflare.

A ponte consulta comandos a cada cinco segundos, mas o D1 só recebe o snapshot quando contatos ou falhas realmente mudam. Em repouso, apenas um heartbeat por minuto é gravado; o painel considera a instalação online por 90 segundos para cobrir esse intervalo sem regravar contatos.

Infraestrutura: frontend React em `web/tino-control`, API Worker e migrações D1 em `workers/tino-control-api`. Segredos são configurados com `wrangler secret put` e nunca pertencem ao repositório.

### Proteção do atendimento comercial (v0.31.4)

Ao mudar para Público, confira a prévia por conta e clique em **Ativar comercial com proteção**. O Tino considera o histórico disponível no dispositivo, a data de São Paulo, os envios das últimas 24 horas e as conversas pendentes. A prévia conta cada conversa em uma única categoria. A proteção também vale na ativação por comando.

Em **Conversas**, use **Assumir atendimento** para interromper a IA naquela conversa. Mensagens manuais detectadas no celular, no WhatsApp Web ou na tela Conversas também interrompem as próximas respostas. Mensagens já entregues ao WhatsApp não podem ser canceladas. A proteção permanece após a meia-noite e ao reiniciar.

Use **Liberar para IA** quando a recepção terminar. Isso encerra o orçamento em andamento e permite atender novas mensagens com o comercial ativo. O Tino não responde retroativamente. Se a sincronização ainda estiver em andamento, aguarde antes de liberar. O histórico não sincronizado no dispositivo pode exigir intervenção manual.

### Conferência do orçamento comercial

Antes de consultar a disponibilidade ou encaminhar um grupo, o Tino mostra as datas, diárias e ocupação. O hóspede confirma com **sim**, pede **corrigir** ou informa uma alteração. Exemplos de mensagens aceitas incluem “saída dia 28”, “entrada 25/02/2027”, “quarto 2, 3 adultos” e “quarto 1, 1 criança de 5 anos”. Para mudar ambos os dias de uma vez, envie as duas datas completas. Um dia isolado mantém o mês e o ano do campo escolhido.

O resumo atualizado exige nova confirmação. **Voltar** abandona a edição que ainda aguarda dados. Ao diminuir o número de quartos, permanecem os primeiros quartos da lista. Ao aumentar, o Tino pergunta a ocupação dos novos quartos. Acima de seis quartos o fluxo usa totais do grupo. Ao voltar de grupo para quartos individuais, será preciso redistribuir os hóspedes.

Antes da etapa de pagamento, **corrigir** também permite revisar uma proposta já enviada. As opções anteriores são descartadas e uma nova consulta depende de confirmação. Se faltar o resultado de algum quarto, não há seleção parcial. É possível tentar novamente, alterar as datas ou falar com a recepção.

## Central de Aprendizado

No menu **Aprendizado → Conversas e histórico**, selecione somente conversas privadas da conta Comercial que você tem autorização para analisar. A seleção e os dois controles são independentes. A observação e o uso automático começam desligados. Salve as preferências antes de analisar.

- **Analisar histórico** usa 7, 30, 60 ou 90 dias corridos dos textos já sincronizados no computador. Não recupera mensagens ausentes. O processamento local busca uma pergunta com “?” seguida de uma resposta de texto da recepção em até 30 minutos. Exclui grupos, operadores reconhecidos, anexos e respostas identificadas no registro local de envios do robô. Outros dispositivos ou automações sem registro local podem gerar sugestões incorretas.
- **Observar novas respostas** verifica as conversas selecionadas a cada 45 segundos com o aplicativo aberto, mesmo com o modo Público desligado. Para períodos em que o aplicativo ficou fechado, use o histórico.
- **Para revisar** recebe propostas classificadas por assunto, sem duplicatas idênticas. Remova nomes e referências pessoais. A filtragem automática é limitada. Não aprove exceções, valores, disponibilidade ou informações privadas. Textos com números, links e termos financeiros são bloqueados. Cadastre perguntas gerais com “?” e respostas de até 420 caracteres.
- **Aprovadas** permite editar, retirar de uso ou excluir. A exclusão remove os textos da central e mantém uma impressão digital para não sugerir novamente o mesmo par. O histórico original do WhatsApp permanece. Pendências com mais de 90 dias são limpas ao consultar a central. O registro mostra as 100 decisões mais recentes com o usuário do Windows. Restrinja o acesso ao computador e aos arquivos locais.
- **Usar respostas aprovadas** habilita a consulta durante o atendimento comercial, respeitando as pausas humanas. Correspondências exatas são locais. Para perguntas semelhantes, a seleção envia apenas termos de um vocabulário controlado ao Cloudflare, com Groq como alternativa configurada. A IA escolhe um índice entre até oito perguntas candidatas. O Tino usa o texto aprovado, sem reescrita. Sem correspondência, continua o fluxo normal e suas integrações já configuradas. Isso não altera os pesos dos modelos.
