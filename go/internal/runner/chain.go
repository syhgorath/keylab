package runner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"keylab/internal/manifest"
)

// Tek tık zinciri (arayüzdeki "Kur"): önizleme → uygulama → kontrol TEK koşuda, aynı terminalde. Her adım kendi kapılarından geçer, kendi
// günlüğünü ve sonuç kaydını yazar; bir adım başarısızsa sonrakiler çalışmaz. Sudo parolası bir kez sorulur: yalnız bu sürecin belleğinde tutulur,
// Ansible'a boru ile (--become-password-file /dev/fd/3) verilir; diske, günlüğe, komut satırına ya da ortam değişkenine yazılmaz.

// Chain: zincirin adımları.
type Chain struct {
	Flow   []string // ayar kartının ya da ayarın bildirdiği adımlar (`flow`); doluysa Pre kullanılmaz
	Pre    []string // eylemin önkoşulları (salt okunur; önizleme)
	Action string   // değiştiren eylem
	Post   []string // eylemin dokunduğu ayar kartlarının okumaları (kontrol)
	Ask    bool     // inceleme zinciri: eylemin e/h onayını düğme vermez, önizlemeden sonra terminalde sorulur
}

// Steps: koşulma sırasıyla bütün adımlar.
func (c Chain) Steps() []string {
	if len(c.Flow) > 0 {
		return append(append([]string(nil), c.Flow...), c.Post...)
	}
	return append(append(append([]string(nil), c.Pre...), c.Action), c.Post...)
}

// settingFlow: "Kur" bir ayarın kendi düğmesiyse ve ayar bu eylemi içeren bir akış bildiriyorsa (`settings[].flow`) onun adımları, yoksa kartınki.
func settingFlow(info []string, action, setting string) []string {
	if setting != "" {
		if steps := strings.Split(manifest.InfoGet(info, "setting."+setting+".flow"), ","); has(steps, action) {
			return steps
		}
	}
	return cardFlow(info, action)
}

// cardFlow: eylem bir kartın uygulama eylemiyse ve o kart bu eylemi içeren bir akış bildiriyorsa akışın adımları.
func cardFlow(info []string, action string) []string {
	cards := map[string]bool{} // bu eylemin uygulandığı kartlar
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, apply := strings.CutSuffix(key, ".apply"); ok && apply && strings.HasPrefix(id, "setting.") && has(strings.Split(val, ","), action) {
			if card := manifest.InfoGet(info, id+".card"); card != "" {
				cards[card] = true
			}
		}
	}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if card, flow := strings.CutSuffix(key, ".flow"); ok && flow && cards[strings.TrimPrefix(card, "setting_card.")] {
			if steps := strings.Split(val, ","); has(steps, action) {
				return steps
			}
		}
	}
	return nil
}

// ChainPlan: zinciri manifestten çıkarır. İki tür vardır: bir ayar kartının uygulama eylemi ("Kur": düğme e/h onayıdır, sonunda kontrol) ve
// kartı olmayan, önizlemesi (requires) bulunan e/h onaylı eylem ("Önizle ve uygula": e/h terminalde sorulur; yalnız `<kart>_kaldir` eyleminde sonunda o kart okunur). Yıkıcı eylem
// ancak sunucu adı onayı istiyorsa ve bir karta bağlıysa kabul edilir (o onay terminalde elle verilir).
// setting: düğmesine basılan ayar (boş: kartın ortak düğmesi); eylem o ayarın uygulama eylemi olmalıdır.
func ChainPlan(info []string, action, platform, setting string) (Chain, error) {
	c := Chain{Action: action}
	if setting != "" && !has(strings.Split(manifest.InfoGet(info, "setting."+setting+".apply"), ","), action) {
		return c, fmt.Errorf("'%s' bu eylemle (%s) uygulanan bir ayar değil.", setting, action)
	}
	if !Mutating(info, action) {
		return c, errors.New("Zincir yalnız değişiklik yapan eylem içindir.")
	}
	reads, linked := affectedReads(info, action)
	if flow := settingFlow(info, action, setting); flow != nil {
		for _, step := range flow {
			if !manifest.ActionOnPlatform(info, step, platform) {
				return c, fmt.Errorf("Akış adımı '%s' bu sunucunun platformuna uygulanmaz.", step)
			}
		}
		c.Flow = flow
		for _, r := range reads {
			if !has(flow, r) && postRead(info, r, platform) && !has(c.Post, r) {
				c.Post = append(c.Post, r)
			}
		}
		return c, nil
	}
	c.Ask = !linked || manifest.ActionGet(info, action, "ask_after_preview") == "yes"
	if c.Ask && (manifest.ActionGet(info, action, "confirm") != "yes-no" || manifest.ActionGet(info, action, "requires") == "") {
		return c, fmt.Errorf("'%s' zincirlenmez: bir ayar kartının uygulama eylemi ya da önizlemesi olan e/h onaylı bir eylem olmalı.", action)
	}
	// uygulama kaldırma (`<kart>_kaldir`): ayar eylemi değildir ama sonunda o kart yeniden okunur ki rozet eski kalmasın
	if card, removal := strings.CutSuffix(action, "_kaldir"); c.Ask && removal {
		reads = cardReads(info, card)
	}
	if has(strings.Split(manifest.ActionGet(info, action, "effects"), ","), "destructive") && manifest.ActionGet(info, action, "confirm") != "type-server-name" {
		return c, fmt.Errorf("'%s' yıkıcı ve sunucu adı onayı istemiyor; zincirlenmez.", action)
	}
	for _, r := range strings.Split(manifest.ActionGet(info, action, "requires"), ",") {
		if r == "" {
			continue
		}
		if Mutating(info, r) {
			return c, fmt.Errorf("Önkoşul '%s' değişiklik yapıyor; zincirlenmez.", r)
		}
		c.Pre = append(c.Pre, r)
	}
	for _, step := range append(append([]string(nil), c.Pre...), action) {
		if manifest.ActionGet(info, step, "terminal") == "yes" {
			return c, fmt.Errorf("'%s' terminal adımı; zincirlenmez.", step)
		}
		if manifest.ActionGet(info, step, "fresh_login") == "yes" {
			return c, fmt.Errorf("'%s' yeni giriş ister; zincirlenmez.", step)
		}
	}
	for _, r := range reads {
		if !has(c.Post, r) && !has(c.Pre, r) && postRead(info, r, platform) {
			c.Post = append(c.Post, r)
		}
	}
	return c, nil
}

// postRead: zincir sonunda kontrol olarak koşabilecek okuma (salt okunur, onaysız, sıradan).
func postRead(info []string, r, platform string) bool {
	confirm := manifest.ActionGet(info, r, "confirm")
	return !Mutating(info, r) && (confirm == "" || confirm == "none") && manifest.ActionOnPlatform(info, r, platform) &&
		manifest.ActionGet(info, r, "terminal") != "yes" && manifest.ActionGet(info, r, "fresh_login") != "yes" && manifest.ActionGet(info, r, "secret_input") == ""
}

// affectedReads: eylemin dokunduğu okumalar: onu apply_via'da sayan ayarların okuması ile o ayarların kartlarındaki (diğer ayarların ve sağlık
// özetinin) okumalar. İlgisiz kartlar kontrol edilmez: paket büyüdükçe tek tık uzamasın. linked: eylem en az bir ayarın uygulama eylemi.
func affectedReads(info []string, action string) (reads []string, linked bool) {
	ids, cards := map[string]bool{}, map[string]bool{} // "setting.<id>" ve "setting_card.<id>"
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, apply := strings.CutSuffix(key, ".apply"); ok && apply && strings.HasPrefix(id, "setting.") && has(strings.Split(val, ","), action) {
			ids[id], linked = true, true
		}
	}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, card := strings.CutSuffix(key, ".card"); ok && card && ids[id] {
			cards["setting_card."+val] = true
		}
	}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, card := strings.CutSuffix(key, ".card"); ok && card && cards["setting_card."+val] {
			ids[id] = true
		}
	}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, read := strings.CutSuffix(key, ".read"); ok && read && (ids[id] || cards[id]) {
			reads = append(reads, val)
		}
	}
	return reads, linked
}

// cardReads: bir ayar kartının okumaları: kartın sağlık özeti ve karttaki ayarlar.
func cardReads(info []string, card string) (reads []string) {
	ids := map[string]bool{"setting_card." + card: true}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, in := strings.CutSuffix(key, ".card"); ok && in && val == card {
			ids[id] = true
		}
	}
	for _, line := range info {
		key, val, ok := strings.Cut(line, "=")
		if id, read := strings.CutSuffix(key, ".read"); ok && read && ids[id] {
			reads = append(reads, val)
		}
	}
	return reads
}

func has(list []string, x string) bool {
	for _, v := range list {
		if v == x {
			return true
		}
	}
	return false
}

// runChain: adımları sırayla koşar; çıkış kodu ilk başarısız adımınkidir. record her koşulan adım için çağrılır.
func (ec *ExecCtx) runChain(info []string, id, ver string, c Chain, record func(action string, res ExecResult)) int {
	ec.chain = true
	steps := c.Steps()
	done := false // değiştiren eylem başarıyla bitti
	pending := "" // son adımın bildirdiği "onay bekliyor" bilgisi (pending=yes|no)
	var ran []string
	sent := false // bu koşuda vuruş dizisi sunucuya yazıldı
	for i, a := range steps {
		inFlow := i < len(c.Flow)
		fresh := manifest.ActionGet(info, a, "fresh_login") == "yes"
		label := chainLabel(info, c, i, a, inFlow, fresh)
		ec.say("\n── Adım %d/%d · %s: %s ──\n", i+1, len(steps), label, a)
		if inFlow {
			if on, err := ec.stepOn(info, a); err != nil {
				return ec.refuse("Değişkenler geçersiz; adım koşulmadı: " + err.Error())
			} else if !on {
				ec.say("✔ %s kapalı; adım atlandı.\n", manifest.ActionGet(info, a, "when_var"))
				continue
			}
		}
		if inFlow && fresh && pending == "no" {
			ec.say("✔ Onay bekleyen değişiklik yok; yeni giriş gerekmiyor, adım atlandı.\n")
			continue
		}
		if inFlow && (fresh || manifest.ActionGet(info, a, "terminal") == "yes") {
			ec.dropTypeahead() // önceki adımlar sürerken yazılanlar bu adımın sorularına gitmesin
		}
		var finish func(bool)
		if fresh {
			f, rc, ok := ec.openFreshLogin(a)
			if !ok {
				return rc
			}
			finish = f
		}
		res := ec.runChainStep(info, id, ver, c, a, inFlow, finish, record)
		if res.RC == 0 && inFlow {
			ran = append(ran, a)
			sent = sent || manifest.ActionGet(info, a, "secret_input") == SecretKnock
			ec.knockAccepted(res, fresh, sent)
			if p := resultValue(res.Result, "pending"); p != "" {
				pending = p
				ec.notePending(res, p)
			}
		}
		if res.RC != 0 {
			ec.chainStopped(label, a, inFlow, fresh, done)
			return res.RC
		}
		done = done || a == c.Action
	}
	if len(c.Flow) > 0 {
		steps = append(ran, c.Post...)
	}
	ec.say("\n✅ Tamamlandı: %s\n", strings.Join(steps, " → "))
	return 0
}

// stepOn: akış adımının koşulu (`when_var`): değişkenin bu koşudaki değeri true ise ya da koşul bildirilmemişse adım koşar.
func (ec *ExecCtx) stepOn(info []string, a string) (bool, error) {
	name := manifest.ActionGet(info, a, "when_var")
	if name == "" {
		return true, nil
	}
	forced := map[string]string{}
	sets, err := RunSets(info, a, ec.RunSet)
	if err != nil {
		return false, err
	}
	for _, kv := range sets {
		k, v, _ := strings.Cut(kv, "=")
		forced[k] = v
	}
	return VarOn(filepath.Join(ec.PkgDir, "component.json"), ec.values(), forced, name)
}

// VarOn: bool değişkenin birleştirilmiş değeri (koşuya özel > değer dosyası > varsayılan) true mu. Uygulama da aynı kuralı kullanır.
func VarOn(manifestPath, valuesPath string, forced map[string]string, name string) (bool, error) {
	v, err := manifest.EffectiveVars(manifestPath, valuesPath, forced, name)
	return v[name] == "true", err
}

// knockAccepted: adım, sunucunun YENİ vuruş dizisiyle çalıştığını gösterdiyse saklanan eskisi unutulur: sonuçta knock=yes olmalı, onay bekleyen
// değişiklik kalmamalı ve dizi ya bu koşuda yazılmış ya da kapalı portu açmış olmalı.
func (ec *ExecCtx) knockAccepted(res ExecResult, fresh, sent bool) {
	if ec.KnockAccepted != nil && res.RC == 0 && resultValue(res.Result, "knock") == "yes" && (fresh || resultValue(res.Result, "pending") == "no") {
		ec.KnockAccepted(sent)
	}
}

// chainLabel: adımın başlıkta görünen türü.
func chainLabel(info []string, c Chain, i int, a string, inFlow, fresh bool) string {
	switch {
	case i < len(c.Pre):
		return "Önizleme"
	case a == c.Action:
		return "Uygulama"
	case inFlow && fresh:
		return "Yeni girişle onay"
	case inFlow && manifest.ActionGet(info, a, "terminal") == "yes":
		return "Terminal adımı"
	case inFlow && Mutating(info, a):
		return "Hazırlık"
	case inFlow:
		return "Önizleme"
	}
	return "Kontrol"
}

// openFreshLogin: yeni girişli adım için girişi açar. ok=false → zincir rc ile biter.
func (ec *ExecCtx) openFreshLogin(a string) (finish func(bool), rc int, ok bool) {
	if ec.FreshLogin == nil {
		ec.say("⛔ Bu adım yeni bir giriş ister; burada açılamıyor.\n")
		return nil, 1, false
	}
	f, err := ec.FreshLogin()
	if err != nil {
		ec.say("%v\n", err)
		ec.notConfirmed(a)
		return nil, 1, false
	}
	return f, 0, true
}

// runChainStep: tek adımı koşar, yeni girişi kapatır ve (reddedilmediyse) kaydeder.
func (ec *ExecCtx) runChainStep(info []string, id, ver string, c Chain, a string, inFlow bool, finish func(bool), record func(action string, res ExecResult)) ExecResult {
	// Düğmeye basmak yıkıcı OLMAYAN eylemin "devam edilsin mi" onayıdır; sunucu adı onayı ve değişken uyarıları yine terminalde sorulur.
	// (yıkıcı eylemde onay kuralı her zaman "type-server-name"dir: doğrulayıcı yükseltir, ChainPlan da denetler)
	// akışta düğme, adımların evet/hayır onayıdır
	ec.autoYes = !c.Ask && (inFlow || a == c.Action) && manifest.ActionGet(info, a, "ask_after_preview") != "yes" && manifest.ActionGet(info, a, "confirm") == "yes-no"
	res := ExecAction(ec, info, id, ver, a)
	ec.autoYes = false
	if finish != nil {
		finish(res.RC == 0)
	}
	if res.RC != Refused {
		record(a, res)
	}
	return res
}

// notePending: akış adımının bildirdiği "onay bekliyor" durumunu işler (iki adımlı giriş işareti, kalan süre iletisi).
func (ec *ExecCtx) notePending(res ExecResult, p string) {
	if p != "yes" {
		return
	}
	// sunucu yeni girişte doğrulama kodu isteyecek: onaydan ÖNCE işaretlenir (onaylanmasa da sunucu geri dönene dek geçerli)
	if resultValue(res.Result, "totp") == "yes" && ec.MarkTwoFA != nil {
		ec.MarkTwoFA()
	}
	if left := resultValue(res.Result, "remaining_seconds"); left != "" && strings.Trim(left, "0123456789") == "" {
		ec.say("⏳ Değişiklik onay bekliyor: kalan süre %s sn.\n", left)
	}
}

// chainStopped: başarısız adımın nedenini söyler.
func (ec *ExecCtx) chainStopped(label, a string, inFlow, fresh, done bool) {
	switch {
	case inFlow && fresh:
		ec.notConfirmed(a)
	case done && !inFlow:
		ec.say("⚠️  Uygulama tamamlandı; kontrol adımı başarısız (%s). Kartta \"Kontrol et\" ile yeniden okuyabilirsiniz.\n", a)
	default:
		ec.say("⛔ %s adımında durdu (%s); sonraki adımlar çalıştırılmadı.\n", label, a)
	}
}

func (ec *ExecCtx) notConfirmed(action string) {
	ec.say("⛔ Onaylanmadı (%s). Onay bekleyen değişiklik süre dolunca sunucuda geri alınır; süre dolmadan '%s' eylemini yeniden çalıştırabilirsiniz.\n", action, action)
}

// resultValue: sonuç satırlarından bir anahtarın değeri ("" = bildirilmemiş).
func resultValue(result []string, key string) string {
	for _, l := range result {
		if k, v, ok := strings.Cut(l, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// becomePassword: sudo parolasını bu koşuda BİR KEZ alır: kasadan geldiyse sunucuda tek başına denenir, kabul edilmezse ya da kasada yoksa
// terminalde (yankısız) sorulur. Boş yanıt: sunucu parola istemiyor.
func (ec *ExecCtx) becomePassword() (string, error) {
	if ec.secretAsked {
		return ec.secret, nil
	}
	if pw := ec.savedSudo; pw != "" {
		ec.savedSudo = "" // en çok bir kez denenir: art arda yanlış parola hesabı kilitleyebilir
		rc, _ := ec.trySudo(pw)
		if err := ec.ctx().Err(); err != nil {
			return "", errors.New("İptal edildi.")
		}
		switch rc {
		case 0:
			ec.say("🔑 Sudo parolası şifreli kasadan alındı.\n")
			ec.secret, ec.secretAsked, ec.sudoProven = pw, true, true
			return pw, nil
		case 255:
			ec.say("⚠️  Kasadaki sudo parolası denenemedi (ssh bağlantısı kurulamadı).\n")
		default:
			ec.say("⚠️  Kasadaki sudo parolası sunucuda kabul edilmedi; değiştiyse kasadaki kaydı yenileyin (Ayarlar > Şifreli kasa).\n")
		}
	}
	restore, err := echoOff(ec.Stdin)
	if err != nil {
		return "", errors.New("Parola istemi açılamadı: terminalde yazılanlar gizlenemiyor.")
	}
	defer restore()
	ec.say("🔑 %s sudo parolası (bu koşuda bir kez sorulur, yazarken görünmez; parola istemiyorsa yalnız Enter): ", ec.sudoOwner())
	type line struct {
		s   string
		err error
	}
	ch := make(chan line, 1)
	in := ec.input()
	go func() {
		s, err := in.ReadString('\n')
		ch <- line{s, err}
	}()
	select {
	case <-ec.ctx().Done():
		ec.say("\n")
		return "", errors.New("İptal edildi.")
	case l := <-ch:
		ec.say("\n")
		if l.err != nil {
			return "", errors.New("Parola alınamadı.")
		}
		ec.secret, ec.secretAsked = strings.TrimRight(l.s, "\r\n"), true
		return ec.secret, nil
	}
}

// echoOff: girdi gerçek bir terminalse yankıyı kapatır; dönen işlev geri açar. Terminal değilse (boru, test) bir şey yapmaz.
var echoOff = func(in any) (func(), error) {
	f, ok := in.(*os.File)
	if !ok {
		return func() {}, nil
	}
	if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return func() {}, nil
	}
	stty := func(arg string) error {
		cmd := exec.Command("stty", arg)
		cmd.Stdin = f
		return cmd.Run()
	}
	if err := stty("-echo"); err != nil {
		return nil, err
	}
	return func() { _ = stty("echo") }, nil
}

// passwordPipe: parolayı yalnız çocuk sürecin okuyacağı bir boruya koyar (yazma ucu hemen kapanır).
func passwordPipe(pw string) (*os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_, err = w.WriteString(pw + "\n")
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}
