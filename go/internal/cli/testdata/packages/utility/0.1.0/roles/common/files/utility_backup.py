#!/usr/bin/env python3
"""utility: yedekleme ve geri yükleme (hedef sunucuda çalışır; yalnızca standart kütüphane).

Girdi: tek bir JSON bağımsız değişkeni (ansible.builtin.script `cmd:` ile). Çıktı: stdout'a tek satır JSON.

  {"mode": "backup",  "dir": "/var/backups/utility", "paths": ["/etc/localtime", ...]}      # yedek adı = UTC zaman damgası (betik üretir)
  {"mode": "restore", "dir": "/var/backups/utility", "from": "", "dry_run": false}      # from boş = en son yedek

Yedek:  <dir>/<stamp>/        (0700)
          manifest.json       (0600)  her yol için: durum (absent/file/symlink), mod, uid/gid, bağ hedefi, sha256, saklanan dosya
          files/<n>           (0600)  dosya içerikleri
Geri yükleme YALNIZ aşağıdaki katalogdaki yollara yazar (kurcalanmış bir manifest başka yola yazdıramasın); katalog dışı yol atlanır ve sayılır.
