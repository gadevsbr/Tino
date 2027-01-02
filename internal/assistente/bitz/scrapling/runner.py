"""Bitz UI driver. Credentials arrive only through stdin; stdout is a JSON result.

Scrapling owns the browser lifecycle. No replay of an action containing a save.
The Vue model is READ ONLY, used to verify the UI actually accepted each action.
"""
import json
import logging
import re
import sys
import unicodedata
from datetime import datetime
from urllib.parse import urljoin, urlsplit

from scrapling.fetchers import DynamicFetcher


def normalized(value):
    return ' '.join(''.join(c for c in unicodedata.normalize('NFD', value)
                           if not unicodedata.combining(c)).lower().split())


class FlowError(Exception):
    pass


class Flow:
    def __init__(self, request):
        self.request = request
        self.stage = 'login'
        self.result = {'ok': False, 'stage': self.stage, 'code': 'not_started'}

    def run(self, page):
        try:
            self.perform(page)
        except FlowError as exc:
            self.result = {'ok': False, 'stage': self.stage, 'code': str(exc)}
        except Exception:
            # Browser errors can contain field values, page text or URLs.
            self.result = {'ok': False, 'stage': self.stage, 'code': 'browser_or_timeout'}

    def perform(self, page):
        r = self.request
        page.set_default_timeout(45000)
        try:
            page.locator('#username').wait_for(state='visible', timeout=60000)
            page.wait_for_timeout(1500)
            page.locator('#username').fill(r['username'])
            page.locator('#password').fill(r['password'])
            page.locator('#loginButton').click()
            page.locator('#btn-add-reserva').wait_for(state='visible', timeout=90000)
        except Exception as exc:
            detail = ''
            try:
                detail = page.evaluate("() => (document.body.innerText || '').replace(/\\s+/g, ' ').slice(0, 200)")
            except Exception:
                pass
            raise FlowError('login_not_completed:' + detail) from exc
        if r['mode'] == 'login':
            self.result = {'ok': True, 'stage': 'login', 'code': 'authenticated'}
            return
        if r['mode'] == 'rooms':
            self.read_panel(page)
            return
        if r['mode'] == 'release_room':
            self.release_room(page)
            return
        if r['mode'] == 'cash_report':
            self.cash_report(page)
            return

        # Direct-request path first (mapped from a real HAR capture):
        # pessoa by CPF -> available rooms -> disponibilidade -> verifica -> save.
        # Falls back to the click wizard only if it fails before any save.
        try:
            if self.api_reservation(page):
                return
        except FlowError:
            raise
        except Exception:
            pass
        self.stage = 'identity'
        modal = page.locator('#modal-reserva')
        opened = False
        for _ in range(3):
            page.locator('#btn-add-reserva').click()
            try:
                modal.locator('#reserva_cpf').wait_for(state='visible', timeout=3000)
                opened = True
                break
            except Exception:
                pass
        if not opened:
            raise FlowError('identity_form_not_opened')
        try:
            modal.locator('#reserva_cpf').fill(r['cpf'])
        except Exception as exc:
            raise FlowError('cpf_field_unavailable') from exc
        try:
            modal.locator('[title="Pesquisar por CPF"]').click()
        except Exception as exc:
            raise FlowError('cpf_search_unavailable') from exc
        try:
            page.wait_for_function('Number(vueReserva.reserva.pessoa_id) > 0')
        except Exception as exc:
            raise FlowError('cpf_not_resolved') from exc
        try:
            modal.locator('#btn-avancar').click()
        except Exception as exc:
            raise FlowError('identity_advance_failed') from exc

        self.stage = 'dates'
        for selector, value in [('#reserva_data_reserva', r['checkin']),
                                ('#reserva_data_saida', r['checkout'])]:
            field = modal.locator(selector)
            field.wait_for(state='visible')
            field.press('ControlOrMeta+A')
            field.press_sequentially(value, delay=70)
            field.press('Tab')
            if field.input_value() != value:
                raise FlowError('date_not_accepted')
        self.stage = 'dates_status'
        modal.get_by_role('button', name=re.compile(r'Pré Reserva', re.I)).click()
        modal.get_by_role('button', name=re.compile(r'Aberto', re.I)).click()
        self.verify_model(page, [], [])
        self.stage = 'sales_channel'
        modal.locator('#btn-avancar').click()
        # The actual wizard has a sales-channel step between dates and UHs.
        modal.locator('#reserva_canalVenda').wait_for(state='visible')
        modal.locator('#btn-avancar').click()
        modal.locator('#btn-add-quarto-reserva').wait_for(state='visible')

        self.stage = 'rooms_open'
        modal.locator('#btn-add-quarto-reserva').click()
        picker = page.locator('#modal-quarto-reserva')
        picker.wait_for(state='visible')
        self.stage = 'rooms_table'
        rows = picker.locator('#table-quartos-disponiveis-reserva tr')
        rows.first.wait_for(state='visible')
        try:
            picker.locator('#table-quartos-disponiveis-reserva tr td:nth-child(3)').first.wait_for(
                state='visible', timeout=15000)
        except Exception as exc:
            raise FlowError('no_rooms_available') from exc
        selected = []
        allowed_by_category = r.get('allowed_rooms') or [[] for _ in r['categories']]
        for category_index, category in enumerate(r['categories']):
            self.stage = 'rooms_category'
            allowed = {str(number) for number in (allowed_by_category[category_index] or [])}
            chosen = None
            self.stage = 'rooms_scan'
            for row in rows.all():
                cells = row.locator('td')
                if cells.count() < 3:
                    continue
                self.stage = 'rooms_read_number'
                number = re.match(r'\s*(\d+)', cells.nth(1).inner_text())
                if not number or number[1] in selected or (allowed and number[1] not in allowed):
                    continue
                self.stage = 'rooms_read_category'
                if normalized(cells.nth(2).inner_text()) == normalized(category):
                    chosen = (row, number[1])
                    break
            if chosen is None:
                raise FlowError('category_unavailable')
            row, number = chosen
            self.stage = 'rooms_select'
            row.locator('td').first.click()
            row.locator('td:first-child i.fa-check-square').wait_for(state='visible')
            selected.append(number)
        self.stage = 'rooms_save'
        picker.locator('#btn-salvar-quarto-reserva').click()
        picker.wait_for(state='hidden')
        self.stage = 'rooms_verify'
        page.wait_for_function('(n)=>vueReserva.reserva.quartosSelecionados.length===n', arg=len(selected))
        self.verify_model(page, selected, r['categories'])

        self.stage = 'review'
        modal.locator('#btn-avancar').click()
        modal.locator('#reserva_valor_sinal').wait_for(state='visible')
        modal.locator('#btn-avancar').click()
        modal.locator('#btn-salvar-p').wait_for(state='visible')
        self.verify_model(page, selected, r['categories'])
        if r['mode'] == 'probe':
            self.result = {'ok': True, 'stage': 'review', 'code': 'verified_without_save', 'rooms': selected}
            return

        self.stage = 'save'
        save_url = urljoin(page.url, page.evaluate('vueReserva.urlSave'))
        if urlsplit(save_url).netloc != urlsplit(r['url']).netloc:
            raise FlowError('unexpected_save_origin')
        # Exactly one final click. A timeout is ambiguous; never retry a save.
        with page.expect_response(lambda response: response.url == save_url
                                  and response.request.method == 'POST', timeout=60000) as saved:
            modal.locator('#btn-salvar-p').click()
        response = saved.value
        data = response.json()
        if not response.ok or data.get('status') is not True or not data.get('id') or not data.get('codigo'):
            raise FlowError('save_not_confirmed')
        page.wait_for_function('(id)=>String(vueReserva.reserva.id)===String(id) && vueReserva.enableSaveButton===false', arg=data['id'])
        self.stage = 'completion'
        page.wait_for_timeout(20000)
        self.result = {'ok': True, 'stage': 'completion', 'code': 'saved',
                       'reference': str(data['codigo']), 'rooms': selected}

    def api_reservation(self, page):
        """Create/probe a pre-reservation by direct requests inside the logged
        session. Returns True when handled; False to fall back to clicks.
        Raises FlowError only after a save attempt (never retry a save)."""
        r = self.request
        self.stage = 'api_open'
        # One click loads the Vue reservation model (vueReserva) and its defaults.
        for _ in range(3):
            page.locator('#btn-add-reserva').click()
            try:
                page.wait_for_function('window.vueReserva && vueReserva.reserva', timeout=5000)
                break
            except Exception:
                continue
        else:
            return False
        self.stage = 'api_reservation'
        result = page.evaluate("""async (req) => {
          const norm = s => String(s||'').normalize('NFD').replace(/[\u0300-\u036f]/g,'').toLowerCase().replace(/\s+/g,' ').trim();
          const post = async (url, body, type) => {
            const res = await fetch(url, {method:'POST', headers:{'X-Requested-With':'XMLHttpRequest', ...(type?{'Content-Type':type}:{})}, body});
            const text = await res.text();
            try { return {ok: res.ok, data: JSON.parse(text)}; } catch(e) { return {ok: res.ok, data: null, text: text.slice(0,200)}; }
          };
          // 1) pessoa by CPF
          const pessoa = await post('/sistema/pessoa/get_pessoa_by_documento',
            new URLSearchParams({documento: req.cpf, tipo: 'DOCUMENTO_OU_PASSAPORTE'}),
            'application/x-www-form-urlencoded; charset=UTF-8');
          const modelo = JSON.parse(JSON.stringify(vueReserva.reserva));
          if (pessoa.data && pessoa.data.pessoa && pessoa.data.pessoa.id) {
            modelo.pessoa_id = pessoa.data.pessoa.id;
            modelo.titular = pessoa.data.pessoa.nome || modelo.titular;
          }
          if (!Number(modelo.pessoa_id)) return {handled:false, code:'api_pessoa_unresolved'};
          modelo.cpf = String(req.cpf).replace(/\D/g,'');
          modelo.data_reserva = req.checkin;
          modelo.data_saida = req.checkout;
          modelo.situacao = 'P';
          modelo.forma_pagamento = 'A';
          modelo.valor_sinal = 0;
          // 2) available rooms
          const data = {checkin:req.checkin, checkout:req.checkout, categoriaSuite:'', composicao:'1',
            acessibilidade:false, berco:false, casal:false, ordena_numero:true, reservaid:0,
            situacao:'P', previsaoChegada:'14:00', previsaoSaida:'11:59', tipo:'quarto', posicao:'0'};
          const roomsRes = await fetch('/sistema/quarto/get_quartos_reserva/?data=' + encodeURIComponent(JSON.stringify(data)),
            {headers:{'X-Requested-With':'XMLHttpRequest'}});
          const roomsData = await roomsRes.json().catch(()=>null);
          const quartos = (roomsData && roomsData.quartos) || [];
          if (!quartos.length) return {handled:false, code:'api_no_rooms'};
          const selected = [], used = new Set();
          for (let i = 0; i < req.categories.length; i++) {
            const allowed = new Set((req.allowed_rooms[i]||[]).map(String));
            const chosen = quartos.find(q => {
              const num = (String(q.numero_quarto).match(/\d+/)||[])[0];
              return num && !used.has(num) && (!allowed.size || allowed.has(num)) &&
                     norm(q.descricao) === norm(req.categories[i]);
            });
            if (!chosen) return {handled:false, code:'api_category_unavailable'};
            const num = String(chosen.numero_quarto).match(/\d+/)[0];
            used.add(num);
            const tarifa = (chosen.tarifas||[])[0] || {};
            const dias = [];
            const [d1,m1,y1] = req.checkin.split('/').map(Number);
            const [d2,m2,y2] = req.checkout.split('/').map(Number);
            for (let t = Date.UTC(y1,m1-1,d1); t < Date.UTC(y2,m2-1,d2); t += 86400000) {
              const dt = new Date(t);
              dias.push({dia: String(dt.getUTCDate()).padStart(2,'0')+'/'+String(dt.getUTCMonth()+1).padStart(2,'0')+'/'+dt.getUTCFullYear(),
                         tarifaId: tarifa.id||0, valortarifa: Number(tarifa.valor)||0,
                         valordiaria: Number(tarifa.valor)||0, valortotal: Number(tarifa.valor)||0});
            }
            selected.push({numero: num, entry: {
              quarto: chosen,
              item: {tarifaId: tarifa.id||0, tarifa: tarifa.text||tarifa.descricao||'',
                     valorTarifa: Number(tarifa.valor)||0,
                     pensao: tarifa.pensao || {id:1,label:'CAFÉ DA MANHÃ',observacoes:'Somente café da manhã'},
                     refeicoes: [], tarifaCrianca612Id: 0, tarifaCrianca05Id: 0, tarifaPlan: dias,
                     cafeManha: true, id: modelo.pessoa_id, titular: modelo.titular, cpf: modelo.cpf,
                     tipoNegociacao: 'N', valor: Number(tarifa.valor)||0, valorDesconto: 0,
                     acompanhantes: [], situacao: 'P'},
              lancamentos: [], editado: true, checkin: req.checkin, checkout: req.checkout,
              situacao: 'P', previsao_chegada: '14:00', previsao_saida: '11:59',
              permiteEdicaoDoRateio: true, ocultarCampoDeEdicaoRateio: false}});
          }
          modelo.quartosSelecionados = selected.map(s => s.entry);
          // 3) disponibilidade + verifica (same checks the wizard runs)
          const dispBody = new URLSearchParams();
          selected.forEach((s, i) => {
            dispBody.set(`quartos[${i}][quarto]`, s.entry.quarto.id);
            dispBody.set(`quartos[${i}][checkin]`, req.checkin);
            dispBody.set(`quartos[${i}][checkout]`, req.checkout);
            dispBody.set(`quartos[${i}][previsao_chegada]`, '14:00');
            dispBody.set(`quartos[${i}][previsao_saida]`, '11:59');
            dispBody.set(`quartos[${i}][situacao_reserva]`, 'P');
            dispBody.set(`quartos[${i}][reserva_id]`, '0');
          });
          const disp = await post('/sistema/reserva/disponibilidade-uh', dispBody,
            'application/x-www-form-urlencoded; charset=UTF-8');
          if (!disp.data || disp.data.isValid !== true) return {handled:false, code:'api_disponibilidade'};
          const fd = new FormData();
          fd.append('reserva', JSON.stringify(modelo));
          const ver = await post('/sistema/reserva/verifica-quarto', fd);
          if (!ver.data || ver.data.status !== true) return {handled:false, code:'api_verifica'};
          if (req.mode === 'probe') {
            return {handled:true, ok:true, stage:'review', code:'verified_without_save',
                    rooms: selected.map(s=>s.numero)};
          }
          // 4) save: exactly one attempt, never retried.
          const fd2 = new FormData();
          fd2.append('reserva', JSON.stringify(modelo));
          const saved = await post(vueReserva.urlSave || '/sistema/reserva/save', fd2);
          if (!saved.data || saved.data.status !== true || !saved.data.codigo) {
            return {handled:true, ok:false, stage:'save', code:'save_not_confirmed'};
          }
          return {handled:true, ok:true, stage:'completion', code:'saved',
                  reference: String(saved.data.codigo), rooms: selected.map(s=>s.numero)};
        }""", {'cpf': r['cpf'], 'checkin': r['checkin'], 'checkout': r['checkout'],
               'categories': r['categories'],
               'allowed_rooms': r.get('allowed_rooms') or [[] for _ in r['categories']],
               'mode': r['mode']})
        if not result or not result.get('handled'):
            return False
        self.result = {k: v for k, v in result.items() if k != 'handled'}
        self.stage = self.result.get('stage', 'api_reservation')
        return True


    def read_panel(self, page):
        """Read-only: UH panel grid. Status comes from the Font Awesome glyph
        in each card text; SUJO is a literal prefix; counters are readonly
        inputs followed by their label. Grey justification/period come from
        title attributes when present."""
        self.stage = 'panel_open'
        base = self.request['url'].rstrip('/')
        page.goto(base + '/hotel/painel/uh/', wait_until='domcontentloaded')
        try:
            api_rooms = self._api_rooms(page)
        except Exception:
            api_rooms = None
        if api_rooms:
            self.panel_data = {'rooms': api_rooms, 'counters': {}}
            self.result = {'ok': True, 'stage': 'panel', 'code': 'panel_read',
                           'panel': self.panel_data}
            return
        try:
            page.wait_for_function(
                "Array.from(document.querySelectorAll('h3')).filter(h=>/^\\d{3}/.test(h.textContent.trim())).length>=40",
                timeout=30000)
        except Exception as exc:
            raise FlowError('panel_grid_not_loaded') from exc
        self.stage = 'panel_read'
        data = page.evaluate("""() => {
          const glyphs = {'\uf164':'disponivel','\uf085':'interditado','\uf2ed':'limpeza','\uf023':'ocupado'};
          const rooms = [];
          for (const h of document.querySelectorAll('h3')) {
            const m = h.textContent.trim().match(/^(\\d{3})\\b/);
            if (!m) continue;
            let card = h;
            for (let i=0;i<6 && card.parentElement;i++) {
              card = card.parentElement;
              const t = card.innerText || '';
              if (/\\b(TV|QV|QT|QD|TDV|QDV|QDVM|FDVM|SLX|QFI)\\b/.test(t) && t.length < 80) break;
            }
            const text = (card.innerText || '').replace(/\\s+/g,' ').trim();
            let status = 'desconhecido';
            for (const [g,s] of Object.entries(glyphs)) if (text.includes(g)) status = s;
            if (text.includes('\uf2f6')) status = 'checkin';
            if (status === 'desconhecido') {
              const html = card.innerHTML || '';
              const byClass = {'fa-thumbs-up':'disponivel','fa-cogs':'interditado','fa-cog':'interditado','fa-trash':'limpeza','fa-lock':'ocupado','fa-sign-in':'checkin','fa-arrow-right-to-bracket':'checkin'};
              for (const [cls,s] of Object.entries(byClass)) if (html.includes(cls)) { status = s; break; }
            }
            let bg = '';
            let el = card;
            for (let i=0;i<5 && el;i++) {
              const c = getComputedStyle(el).backgroundColor;
              if (c && c !== 'rgba(0, 0, 0, 0)' && c !== 'transparent') { bg = c; break; }
              el = el.parentElement;
            }
            if (status === 'desconhecido' && bg) {
              const m = bg.match(/\\d+/g).map(Number);
              const [r,g,b] = m;
              const max = Math.max(r,g,b), min = Math.min(r,g,b);
              if (max - min < 25) status = 'interditado';
              else if (g > r && g > b) status = 'disponivel';
              else if (r > 180 && g > 80 && g < 180 && b < 90) status = 'limpeza';
              else if (r > g && r > b) status = 'ocupado';
              else if (b > r && b > g) status = 'checkin';
            }
            const cat = (text.match(/\\b(TV|QV|QT|QD|TDV|QDV|QDVM|FDVM|SLX|QFI)\\b/)||[])[1] || '';
            let title = '';
            const candidates = [card, ...card.querySelectorAll('[title],[data-original-title],[data-title]')];
            let ancestor = card.parentElement;
            for (let i=0;i<6 && ancestor;i++) { candidates.push(ancestor); ancestor = ancestor.parentElement; }
            for (const el of candidates) {
              if (!el.getAttribute) continue;
              for (const attr of ['data-original-title','title','data-title','data-content','data-bs-original-title']) {
                const t = el.getAttribute(attr) || '';
                if (/interdit|observa|manuten/i.test(t)) { title = t.replace(/<[^>]+>/g,' '); break; }
              }
              if (title) break;
            }
            if (!title) {
              for (const el of card.querySelectorAll('*')) {
                for (const attr of el.attributes || []) {
                  if (/observa|manuten/i.test(attr.value)) { title = attr.value.replace(/<[^>]+>/g,' '); break; }
                }
                if (title) break;
              }
            }
            rooms.push({number: parseInt(m[1],10), category: cat, status,
                        dirty: /^SUJO\\b/.test(text), title, text: text.slice(0,60), bg});
          }
          const counters = {};
          for (const input of document.querySelectorAll('input[readonly]')) {
            if (!/^\\d+$/.test(input.value)) continue;
            let name = '';
            let node = input.nextSibling;
            while (node && !name) { name = (node.textContent || '').trim(); node = node.nextSibling; }
            if (!name && input.parentElement) {
              const sib = input.parentElement.nextElementSibling;
              if (sib) name = (sib.innerText || '').trim().split('\\n')[0];
            }
            name = name.replace(/[^A-Za-zÀ-ÿ -]/g,'').trim();
            if (name && name.length <= 20) counters[name] = parseInt(input.value,10);
          }
          return {rooms, counters};
        }""")
        rooms = data.get('rooms') or []
        if len(rooms) < 40:
            raise FlowError('panel_grid_incomplete')
        self.panel_data = {'rooms': rooms, 'counters': data.get('counters') or {}}
        self.result = {'ok': True, 'stage': 'panel', 'code': 'panel_read',
                       'panel': self.panel_data}


    def _room_state(self, number):
        for room in self.panel_data['rooms']:
            if room['number'] == number:
                return room
        raise FlowError('room_not_found')

    def _click_text(self, page, label):
        return page.evaluate("""(label) => {
          const norm = s => (s || '').replace(/\s+/g, ' ').trim().toLowerCase();
          const visible = e => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
          const els = [...document.querySelectorAll('button, a, [role=button], .btn, li, span, div')].filter(visible);
          let el = els.find(e => norm(e.innerText || e.textContent) === label);
          if (!el) el = els.filter(e => norm(e.innerText || e.textContent).includes(label))
                           .sort((a, b) => (a.innerText || '').length - (b.innerText || '').length)[0];
          if (!el) return false;
          el.click();
          return true;
        }""", label.lower())

    def _visible_labels(self, page):
        labels = page.evaluate("""() => {
          const norm = s => (s || '').replace(/\s+/g, ' ').trim();
          const seen = new Set();
          for (const e of document.querySelectorAll('button, a, [role=button], .btn')) {
            const r = e.getBoundingClientRect();
            const t = norm(e.innerText || e.textContent);
            if (r.width > 0 && r.height > 0 && t && t.length <= 40) seen.add(t);
          }
          return [...seen].slice(0, 40);
        }""")
        return '|'.join(labels)[:300]

    def _api_rooms(self, page):
        """Direct internal API (mapped 25/12/2026): GET situacao_suites."""
        data = page.evaluate("""async () => {
          const res = await fetch('/hotel/painel/uh/situacao_suites', {headers: {'X-Requested-With': 'XMLHttpRequest'}});
          if (!res.ok) return null;
          return await res.json();
        }""")
        if not data:
            return None
        if isinstance(data, dict) and isinstance(data.get('dados'), dict):
            data = data['dados']
        items = data if isinstance(data, list) else (data.get('suites') or data.get('quartos') or data.get('data') or [])
        if isinstance(items, dict):
            items = list(items.values())
        rooms = []
        from datetime import datetime
        today = datetime.now().strftime('%Y-%m-%d')
        for item in items:
            if not isinstance(item, dict) or not item.get('numero_quarto'):
                continue
            attrs = item.get('atributos') or {}
            text = normalized(str(attrs.get('text') or ''))
            color = str(attrs.get('color') or '')
            letter = str(item.get('status') or attrs.get('status') or '')
            if letter == 'M' or 'interditado' in text or color == 'bg-gray':
                status = 'interditado'
            elif letter == 'R' or 'reservado' in text or ('check' in text and 'in' in text):
                status = 'checkin'
            elif 'limpeza' in text:
                status = 'limpeza'
            elif 'ocupado' in text or letter == 'L':
                status = 'ocupado'
            elif 'disponivel' in text or 'livre' in text or color == 'bg-green':
                status = 'disponivel'
            else:
                status = 'desconhecido'
            justification = ''
            for key in ('justificativa', 'motivo', 'observacao_interdicao', 'interdicao', 'manutencao'):
                if item.get(key):
                    justification = str(item[key])[:200]
                    break
            if not justification and status == 'interditado':
                # periodo/observacao may carry the block reason; keep short.
                justification = str(item.get('periodo') or '')[:200]
            period = ''
            if item.get('data_inicial') or item.get('data_final'):
                period = f"{item.get('data_inicial') or ''} - {item.get('data_final') or ''}"
            rooms.append({
                'number': int(item['numero_quarto']),
                'category': str(item.get('abreviacao') or ''),
                'status': status,
                'dirty': item.get('is_limpo') is False or normalized(str(item.get('sujo') or '')) == 'sujo',
                'title': ('Observação: ' + justification) if justification else '',
                'text': f"{item['numero_quarto']} {item.get('abreviacao') or ''}".strip(),
                'bg': color,
                'api_id': item.get('id'),
                'api_status': letter,
                'period': period,
                'checkin': bool(item.get('checkin')) or str(item.get('data_inicial') or '')[:10] == today,
                'checkout': bool(item.get('checkout')) or str(item.get('data_final') or '')[:10] == today,
            })
        return rooms if len(rooms) >= 40 else None

    def _api_set_status(self, page, api_id, letter):
        return page.evaluate("""async ([id, status]) => {
          const body = new URLSearchParams({data: JSON.stringify({id: String(id), status})});
          const res = await fetch('/sistema/quarto/quarto/setstatus', {
            method: 'POST',
            headers: {'Content-Type': 'application/x-www-form-urlencoded; charset=UTF-8', 'X-Requested-With': 'XMLHttpRequest'},
            body,
          });
          return res.ok;
        }""", [api_id, letter])

    def release_room(self, page):
        number = int(self.request['room'])
        self.stage = 'release_read'
        base = self.request['url'].rstrip('/')
        page.goto(base + '/hotel/painel/uh/', wait_until='domcontentloaded')
        page.wait_for_timeout(1500)
        rooms = None
        try:
            rooms = self._api_rooms(page)
        except Exception:
            rooms = None
        if rooms:
            self.panel_data = {'rooms': rooms, 'counters': {}}
            room = self._room_state(number)
            if room['status'] == 'interditado':
                justification = normalized(room.get('title') or '')
                if 'sujo' not in justification and not room.get('dirty'):
                    raise FlowError('maintenance_block')
                self.stage = 'release_disponibilizar'
                if not self._api_set_status(page, room['api_id'], 'D'):
                    raise FlowError('setstatus_failed')
                page.wait_for_timeout(1500)
                rooms = self._api_rooms(page)
                if rooms:
                    self.panel_data = {'rooms': rooms, 'counters': {}}
                    room = self._room_state(number)
                if room['status'] == 'interditado':
                    raise FlowError('still_interdicted')
            if room.get('dirty'):
                # Dirty flag: try the same direct call with the clean letter
                # unknown yet, so fall through to the mass-clean UI below.
                pass
            else:
                self.result = {'ok': True, 'stage': 'panel', 'code': 'room_released',
                               'panel': self.panel_data}
                return
        # Fallback: read the grid and use the click flow / mass clean.
        self.read_panel(page)
        room = self._room_state(number)
        if room['status'] == 'interditado':
            justification = normalized(room.get('title') or '')
            if 'sujo' not in justification:
                raise FlowError('maintenance_block')
            self.stage = 'release_disponibilizar'
            for attempt in range(2):
                clicked = page.evaluate("""(number) => {
                  for (const h of document.querySelectorAll('h3')) {
                    if (!h.textContent.trim().startsWith(String(number))) continue;
                    let el = h;
                    for (let i = 0; i < 3 && el.parentElement; i++) el = el.parentElement;
                    el.scrollIntoView({block: 'center'});
                    el.click();
                    return true;
                  }
                  return false;
                }""", number)
                if not clicked:
                    raise FlowError('room_card_not_found')
                page.wait_for_timeout(2000)
                unlock = page.evaluate("""() => {
                  const icon = document.querySelector('.fa-unlock');
                  if (!icon) return false;
                  (icon.closest('button, a, [role=button]') || icon).click();
                  return true;
                }""")
                if not unlock:
                    raise FlowError('unlock_not_found:' + self._visible_labels(page))
                page.wait_for_timeout(1500)
                confirmed = page.evaluate("""() => {
                  const btn = document.querySelector('.swal2-confirm');
                  if (!btn) return false;
                  btn.click();
                  return true;
                }""")
                if not confirmed:
                    raise FlowError('swal_confirm_not_found:' + self._visible_labels(page))
                page.wait_for_timeout(3000)
            page.wait_for_timeout(2000)
            self.read_panel(page)
            room = self._room_state(number)
            if room['status'] == 'interditado':
                raise FlowError('still_interdicted')
        if room.get('dirty'):
            self.stage = 'release_clean'
            opened = page.evaluate("""() => {
              const els = [...document.querySelectorAll('[title], [data-original-title], button, a')];
              const el = els.find(e => /a[cç][oõ]es de uh em massa/i.test(e.getAttribute('title') || e.getAttribute('data-original-title') || ''));
              if (!el) return false;
              el.click();
              return true;
            }""")
            if not opened:
                raise FlowError('mass_actions_not_found')
            page.wait_for_timeout(1500)
            self._click_text(page, 'Limpar e Disponibilizar')
            page.wait_for_timeout(1000)
            checked = page.evaluate("""(number) => {
              const boxes = [...document.querySelectorAll('input[type=checkbox]')];
              for (const box of boxes) {
                let node = box;
                for (let i = 0; i < 5 && node; i++) {
                  node = node.parentElement;
                  if (node && new RegExp('(^|\\D)' + number + '(\\D|$)').test(node.innerText || '') && (node.innerText || '').length < 60) {
                    if (!box.checked) box.click();
                    return box.checked;
                  }
                }
              }
              return false;
            }""", number)
            if not checked:
                raise FlowError('room_checkbox_not_found')
            if not self._click_text(page, 'Limpeza em Massa'):
                raise FlowError('mass_clean_not_found')
            page.wait_for_timeout(1500)
            page.evaluate("""() => { const b = document.querySelector('.swal2-confirm'); if (b) b.click(); }""")
            page.wait_for_timeout(2000)
            self.read_panel(page)
            room = self._room_state(number)
            if room.get('dirty'):
                raise FlowError('still_dirty')
        self.result = {'ok': True, 'stage': 'panel', 'code': 'room_released',
                       'panel': self.panel_data}

    def cash_report(self, page):
        """GET /sistema/relatorio/caixas/<id>/A and parse summary rows."""
        self.stage = 'cash_report'
        cash_id = str(self.request.get('room') or '')
        data = page.evaluate(r"""async (id) => {
          const res = await fetch('/sistema/relatorio/caixas/' + id + '/A', {headers: {'X-Requested-With': 'XMLHttpRequest'}});
          if (!res.ok) return null;
          const html = await res.text();
          const doc = new DOMParser().parseFromString(html, 'text/html');
          // Deleted rows may remain in Bitz's HTML, including in collapsed audit tables.
          // Never infer deletion from colour, visibility, amount or a delete button.
          const folded = s => s.normalize('NFD').replace(/[\u0300-\u036f]/g,'').toLowerCase().trim();
          const inactive = /\b(?:exclusao|exclusoes|excluid[ao]s?|cancelad[ao]s?|removid[ao]s?|deleted|cancelled|canceled|removed)\b/;
          const marked = el => el.closest('[data-excluido="true"],[data-excluido="1"],[data-deleted="true"],[data-cancelado="true"],.deleted,.excluido,.excluida,.cancelado,.cancelada,.cancelled,.canceled,.removed') ||
            inactive.test(folded(el.getAttribute('data-status') || '')) ||
            /line-through/i.test(el.style.textDecoration || '');
          for (const tr of doc.querySelectorAll('tr')) {
            if (!tr.querySelector('table') && (marked(tr) || [...tr.cells].some(c => marked(c) || c.querySelector('del,s,strike') || inactive.test(folded(c.textContent))))) tr.dataset.tinoVoid='1';
          }
          const rows = [];
          for (const tr of doc.querySelectorAll('tr')) {
            if (tr.dataset.tinoVoid) continue;
            const cells = [...tr.querySelectorAll('td,th')].map(c => (c.innerText || '').replace(/\s+/g, ' ').trim());
            if (cells.length === 2 && cells[0] && /R\$|BRL/.test(cells[1])) rows.push(cells);
          }
          const movements = [];
          let section = '', auditTable = false;
          const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_ELEMENT);
          let node;
          while ((node = walker.nextNode())) {
            const t = (node.innerText || '').replace(/\s+/g, ' ').trim();
            const label = t.normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/:$/, '').trim();
            const heading = node.matches('h1,h2,h3,h4,h5,h6,caption,legend,strong,b,th,td,div,span,p') &&
              !node.querySelector('table,tr') &&
              (!node.closest('tr') || node.closest('tr').cells.length === 1);
            if (heading && label && label.length < 100 && !/^\d{2}\//.test(label)) {
              if (inactive.test(folded(label)) || /^cancelamentos?\b/i.test(label)) auditTable = true;
              else if (/^(?:recebimentos?|despesas?|saidas?|resumo|totais|saldo final|formas de pagamento)\b/i.test(label)) auditTable = false;
            }
            if (node.tagName==='TR' && (node.dataset.tinoVoid || auditTable) && node.cells.length>1 && !node.querySelector('table')) {
              const receiptId = node.dataset.recebimentoId || node.dataset.idRecebimento || '';
              const date = [...node.cells].map(c=>c.textContent.trim()).find(v=>/^\d{2}\/\d{2}\/\d{2}/.test(v));
              if (date || receiptId) movements.push({section,receiptId,excluded:true,cells:[date || '']});
            }
            if (node.closest('tr[data-tino-void]') || auditTable) continue;
            if (/^Recebimentos?\b/i.test(label) && !/\d/.test(label)) section = t.replace(/^Recebimentos?\s*/i, '') || 'Recebimento';
            if (/^(?:despesas?|saidas?)(?: do caixa)?$/i.test(label) && !(node.tagName==='TD' && node.parentElement.cells.length>1)) section = 'Despesas';
            if (/^(resumo|totais|saldo final|conferencia|formas de pagamento)$/i.test(label)) section = '';
            if (node.tagName !== 'TR') continue;
            const cells = [...node.cells].map(c => (c.textContent || '').replace(/\s+/g, ' ').trim());
            if (cells.length < 2 || node.querySelector('table')) continue;
            if (section !== 'Despesas') {
              if (cells.length >= 3 && /^\d{2}\/\d{2}\/\d{2}/.test(cells[0])) movements.push({section,cells,receiptId:node.dataset.recebimentoId || node.dataset.idRecebimento || ''});
              continue;
            }
            // Some Bitz tables put an ID before the date or omit the date entirely.
            if (cells.some(c => /^(?:(?:sub\s*total|total|saldo|resumo)\b|(?:despesas?|saídas?):?$)/i.test(c))) continue;
            const valueIndex = cells.findLastIndex(c => /^(?:[-+−(]\s*)?(?:R\$|BRL)\s*[-+−]?\s*\d/i.test(c));
            const last = valueIndex < 0 ? cells.length-1 : valueIndex;
            if (last < 1 || (valueIndex < 0 && !/^[-+−(]?[\d.,]+\)?$/.test(cells[last]))) continue;
            const value = cells.splice(last,1)[0];
            const di = cells.findIndex(c => /^\d{2}\/\d{2}\/(?:\d{4}|\d{2})(?:\s+\d{1,2}:\d{2}(?::\d{2})?)?$/.test(c));
            const date = di < 0 ? '' : cells.splice(di,1)[0];
            if (cells.length > 1 && /^#?\d+$/.test(cells[0])) cells.shift();
            movements.push({section,cells:[date,...(cells.length ? cells : ['Despesa']),value]});
          }
          const text = (doc.body.innerText || '').replace(/\s+/g, ' ');
          const grab = (re) => { const m = text.match(re); return m ? m[1] : ''; };
          return {rows, movements, code: grab(/Código:\s*(\d+)/), opened: grab(/Data Abertura:\s*([0-9/]+ [0-9:]+)/),
                  closed: grab(/Data Fechamento:\s*([0-9/]+ [0-9:]+)/)};
        }""", cash_id)
        if not data or not data.get('rows'):
            raise FlowError('cash_report_empty')
        self.result = {'ok': True, 'stage': 'cash', 'code': 'cash_read', 'cash': data}


    def verify_model(self, page, selected, categories):
        state = page.evaluate('''()=>{const r=vueReserva.reserva;return {
            checkin:r.data_reserva,checkout:r.data_saida,status:r.situacao,payment:r.forma_pagamento,
            rooms:r.quartosSelecionados.map(q=>({category:String(q.quarto.descricao||''),checkin:q.checkin,checkout:q.checkout}))}}''')
        if (state['checkin'], state['checkout'], state['status'], state['payment']) != (
                self.request['checkin'], self.request['checkout'], 'P', 'A'):
            raise FlowError('reservation_state_mismatch')
        if len(state['rooms']) != len(selected):
            raise FlowError('selected_rooms_mismatch')
        if sorted(normalized(q['category']) for q in state['rooms']) != sorted(normalized(c) for c in categories):
            raise FlowError('selected_categories_mismatch')
        for q in state['rooms']:
            if q['checkin'] != self.request['checkin'] or q['checkout'] != self.request['checkout']:
                raise FlowError('room_dates_mismatch')


def execute(request):
    if request.get('mode') not in ('login', 'probe', 'create', 'rooms', 'release_room', 'cash_report'):
        return {'ok': False, 'stage': 'input', 'code': 'invalid_mode'}
    if request['mode'] not in ('login', 'rooms', 'release_room', 'cash_report'):
        try:
            start = datetime.strptime(request['checkin'], '%d/%m/%Y')
            end = datetime.strptime(request['checkout'], '%d/%m/%Y')
            if end <= start or not 1 <= len(request['categories']) <= 6:
                raise ValueError()
        except (KeyError, ValueError, TypeError):
            return {'ok': False, 'stage': 'input', 'code': 'invalid_reservation'}
    # A fresh retry is safe only while still at login: no reservation data has
    # been entered and no save action can have occurred. Never replay later stages.
    for attempt in range(2):
        flow = Flow(request)
        try:
            DynamicFetcher.fetch(request['url'].rstrip('/') + '/login', page_action=flow.run,
                                 executable_path=request['browser'], headless=True,
                                 google_search=False, retries=1, timeout=240000)
        except Exception:
            flow.result = {'ok': False, 'stage': flow.stage, 'code': 'browser_or_timeout'}
        # Scrapling logs/swallow page_action exceptions: never infer success from HTTP 200.
        if flow.result.get('ok'):
            return flow.result
        # Login and identity are safe to repeat in a fresh browser: no dates,
        # room selection or save action have happened yet.
        safe_early_retry = (
            flow.stage in ('login', 'identity') and
            str(flow.result.get('code','')).split(':')[0] in (
                'browser_or_timeout', 'login_not_completed',
                'identity_form_not_opened', 'cpf_field_unavailable',
                'cpf_search_unavailable', 'cpf_not_resolved',
                'identity_advance_failed'))
        if not safe_early_retry or attempt > 0:
            return flow.result
    return flow.result


if __name__ == '__main__':
    logging.disable(logging.CRITICAL)
    try:
        result = execute(json.load(sys.stdin))
    except Exception:
        result = {'ok': False, 'stage': 'input', 'code': 'invalid_input'}
    print(json.dumps(result, ensure_ascii=True), flush=True)
    sys.exit(0 if result.get('ok') else 1)
