# Gerçek VM turu (kullanıcı yapar)

> Bu tur henüz **yapılmadı**. Her satırı sonuç günlüğüne yazın (`seçenek | platform | durum | not`); denenmeyen satırı "denendi" yazmayın.
> Önce her VM'de **snapshot alın**. Komutlar sshpocket menüsü yerine doğrudan playbook ile de çalışır (aşağıda); menü turu kilit PR'ından sonradır.

## Hazırlık
- Kontrol makinesi: `~/Developer/utility` (venv: `python3.13 -m venv .venv && .venv/bin/pip install --require-hashes --only-binary :all: -r requirements.txt`).
- Sunucu girişi: `ubuntutest` IP'si DHCP ile .183/.186/.188 arasında gezer (`server.env`'e bakın); Debian 13 için **düz bir VM** gerekir.
- Envanter dosyası (örnek; IP/kullanıcıyı kendinize göre yazın):
```bash
printf 'utility:\n  hosts:\n    vm:\n      ansible_host: 192.168.1.183\n      ansible_user: KULLANICI\n' > /tmp/utility-inv.yml
printf '{"utility_timezone":"Europe/Istanbul","utility_locale":"en_US.UTF-8","utility_ntp_servers":["pool 2.pool.ntp.org"]}' > /tmp/utility-vars.json
