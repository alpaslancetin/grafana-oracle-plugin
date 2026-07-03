# Oracle Data Source Plugin — Adım Adım Kurulum Kılavuzu

Plugin ID: `custom-oracle-datasource` · Sürüm: 1.0.0 · Gereken Grafana: **12.3+**

---

## 1. Kurulum paketi nedir, içinde ne var?

Dağıtım paketi `package/custom-oracle-datasource-1.0.0.zip` dosyasıdır. Zip'in içinde
tek bir `custom-oracle-datasource/` klasörü bulunur:

| Dosya | Ne işe yarar |
| --- | --- |
| `plugin.json` | Plugin kimliği ve metadata — Grafana plugin'i bununla tanır |
| `module.js` (+ `.map`) | Derlenmiş frontend (Config Editor + Query Editor arayüzleri) |
| `gpx_oracle_linux_amd64` | **Backend binary — Linux x86-64 sunucular için (en yaygın)** |
| `gpx_oracle_linux_arm64` / `gpx_oracle_linux_arm` | Linux ARM sunucular için |
| `gpx_oracle_windows_amd64.exe` | Windows üzerinde çalışan Grafana için |
| `gpx_oracle_darwin_amd64` / `gpx_oracle_darwin_arm64` | macOS (Intel / M-serisi) için |
| `go_plugin_build_manifest` | Build bütünlük manifesti |
| `img/`, `README.md`, `CHANGELOG.md`, `LICENSE` | Logo ve dokümantasyon |

Grafana, çalıştığı işletim sistemine uygun `gpx_oracle_*` binary'sini kendisi seçer;
kullanılmayan binary'ler zarar vermez ama yer kazanmak isterseniz hedef platforma ait
olmayanları silebilirsiniz.

> Oracle Instant Client **gerekmez** — sürücü (go-ora) saf Go'dur, sunucuya ek kütüphane
> kurulmaz. Grafana sunucusundan Oracle listener'a (varsayılan 1521/tcp) ağ erişimi yeterlidir.

Paketi yeniden üretmek için: `npm run build` + `mage` çalıştırıp `dist/` klasörünü
`custom-oracle-datasource` adıyla zip'leyin.

---

## 2. Ön hazırlık: Read-only Oracle kullanıcısı (zorunlu tavsiye)

Plugin'i asla DBA veya şema sahibi hesapla bağlamayın. DBA'inizden aşağıdaki gibi bir
kullanıcı isteyin (tablo adlarını kendi şemanıza göre değiştirin):

```sql
CREATE USER grafana_ro IDENTIFIED BY "GucluBirSifre";
GRANT CREATE SESSION TO grafana_ro;
GRANT SELECT ON app_schema.app_metrics TO grafana_ro;
GRANT SELECT ON app_schema.app_events  TO grafana_ro;
-- Grafana'nın görmesi gereken her tablo/view için ayrı GRANT SELECT
```

Ayrıca `$__timeFilter()` ile kullanacağınız tarih kolonlarında **index** olduğundan emin olun.

---

## 3. Kurulum — Linux sunucu (paket/rpm/deb ile kurulmuş Grafana)

**Adım 1 — Zip'i sunucuya kopyalayın:**

```bash
scp package/custom-oracle-datasource-1.0.0.zip kullanici@grafana-sunucu:/tmp/
```

**Adım 2 — Plugin dizinine açın** (varsayılan plugin dizini `/var/lib/grafana/plugins`):

```bash
sudo unzip /tmp/custom-oracle-datasource-1.0.0.zip -d /var/lib/grafana/plugins/
sudo chown -R grafana:grafana /var/lib/grafana/plugins/custom-oracle-datasource
sudo chmod +x /var/lib/grafana/plugins/custom-oracle-datasource/gpx_oracle_*
```

**Adım 3 — İmzasız plugin'e izin verin.** Plugin Grafana tarafından imzalanmadığı için
`/etc/grafana/grafana.ini` içine ekleyin:

```ini
[plugins]
allow_loading_unsigned_plugins = custom-oracle-datasource
```

(Alternatif: ortam değişkeni `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=custom-oracle-datasource`)

**Adım 4 — Grafana'yı yeniden başlatın:**

```bash
sudo systemctl restart grafana-server
```

**Adım 5 — Yüklendiğini doğrulayın:**

```bash
grep -i "custom-oracle-datasource" /var/log/grafana/grafana.log | tail -5
```

Logda `plugin registered` benzeri bir satır görmelisiniz. Ayrıca Grafana arayüzünde
**Administration → Plugins** altında "Oracle" görünür.

---

## 4. Kurulum — Docker ile çalışan Grafana

`docker-compose.yml` örneği:

```yaml
services:
  grafana:
    image: grafana/grafana:12.3.0
    ports:
      - "3000:3000"
    environment:
      GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS: custom-oracle-datasource
    volumes:
      # zip'i açtığınız klasörü mount edin:
      - ./custom-oracle-datasource:/var/lib/grafana/plugins/custom-oracle-datasource
```

```bash
unzip custom-oracle-datasource-1.0.0.zip -d .
docker compose up -d
```

---

## 5. Kurulum — Windows sunucu

1. Zip'i `C:\Program Files\GrafanaLabs\grafana\data\plugins\` altına açın
   (sonuç: `...\plugins\custom-oracle-datasource\plugin.json`).
2. `conf\custom.ini` içine `[plugins]` bölümüne
   `allow_loading_unsigned_plugins = custom-oracle-datasource` ekleyin.
3. Grafana Windows servisini yeniden başlatın (`services.msc` → Grafana → Restart).

---

## 6. Data source tanımlama (Grafana arayüzü)

1. **Connections → Data sources → Add data source** → listeden **Oracle**'ı seçin.
2. Alanları doldurun:

   | Alan | Değer | Açıklama |
   | --- | --- | --- |
   | Host | `oracle.sirket.local` | Oracle sunucu adresi |
   | Port | `1521` | Listener portu |
   | Connect using | `Service Name` veya `SID` | Bağlantı tipi |
   | Service Name / SID | `ORCLPDB1` | DBA'den alın |
   | Username | `grafana_ro` | **Read-only** kullanıcı |
   | Password | ••• | Şifrelenmiş saklanır, tarayıcıya geri dönmez |

3. **Query protection / Connection pool / Cache** bölümlerindeki varsayılanlar üretim için
   güvenlidir (timeout 30 s, pool 5/2, eş zamanlı 4 sorgu, satır limiti 1.000, cache kapalı).
   Gerekmedikçe artırmayın.
4. **Save & Test** → arkada `SELECT 1 FROM DUAL` çalışır; "Successfully connected to Oracle"
   görmelisiniz.

### Sık karşılaşılan Save & Test hataları

| Mesaj | Neden / Çözüm |
| --- | --- |
| `ORA-12541: TNS no listener` | Host/port yanlış ya da firewall kapalı — Grafana sunucusundan `telnet host 1521` deneyin |
| `ORA-12514: listener does not currently know of service` | Service Name yanlış — DBA'den doğrusunu alın veya SID deneyin |
| `ORA-01017: invalid username/password` | Kullanıcı adı/şifre hatalı |
| `connection test failed ... timeout` | Ağ erişimi yok veya Oracle yanıt vermiyor |

---

## 7. Provisioning ile otomatik tanım (opsiyonel, IaC)

Elle tanımlamak yerine YAML ile: `provisioning/datasources/datasources.yml` dosyasını
Grafana'nın `provisioning/datasources/` dizinine koyun, değerleri ortam değişkenlerinden verin
(`.env.example` şablonuna bakın). Grafana açılışta datasource'u kendisi oluşturur.

Örnek dashboard: `provisioning/dashboards/oracle-sample-dashboard.json` dosyasını
**Dashboards → Import** ile içeri alabilirsiniz.

---

## 8. İlk sorgu

Panel ekleyin → data source olarak Oracle'ı seçin → SQL yazın:

```sql
SELECT sample_time, metric_name, value
FROM   app_metrics
WHERE  $__timeFilter(sample_time)
ORDER  BY sample_time
```

Format: **Time series**, Time column: `SAMPLE_TIME`, Metric column: `METRIC_NAME`.
Sorgu yalnızca **Run/Refresh** butonuna bastığınızda çalışır; yazarken Oracle'a istek gitmez.

Kurallar (plugin zorlar): sadece `SELECT`/`WITH`; `;` ve çoklu statement yasak; satır
limiti yoksa otomatik `FETCH FIRST 1000 ROWS ONLY` eklenir (tavan 10.000).

Time series için `Time column` mutlaka sorgu sonucunda bulunan gerçek Oracle `DATE` veya
`TIMESTAMP` kolonu olmalıdır. `VARCHAR2` içinde tutulan tarih otomatik çevrilmez; table
formatında text olarak görünür, time series formatında ise hata verir. Ek kolonlar
otomatik silinmez; temiz grafik için time/metric/value dışında gereksiz kolon seçmeyin.

---

## 9. Güncelleme ve kaldırma

- **Güncelleme:** Yeni zip'i aynı dizine açıp Grafana'yı yeniden başlatın.
- **Kaldırma:** `/var/lib/grafana/plugins/custom-oracle-datasource` klasörünü silin,
  `grafana.ini`'deki `allow_loading_unsigned_plugins` satırından ID'yi çıkarın, Grafana'yı
  yeniden başlatın. Plugin silinirken açık connection pool otomatik kapatılır.

---

## 10. Üretim kontrol listesi

- [ ] Read-only Oracle kullanıcısı kullanılıyor (DBA/şema sahibi değil)
- [ ] `$__timeFilter` kolonlarında index var
- [ ] Dashboard refresh aralığı ≥ 30 s (min query interval 5 s'nin çok üzerinde)
- [ ] Pool değerleri düşük tutuldu (5 open / 2 idle yeterli)
- [ ] `SELECT *` yerine sadece gerekli kolonlar seçiliyor
- [ ] Paylaşılan dashboard sorguları `EXPLAIN PLAN` ile kontrol edildi
- [ ] Geniş tarih aralıkları yerine SQL içinde aggregate kullanılıyor
