# Oracle Data Source for Grafana

![Grafana 12.3+](https://img.shields.io/badge/Grafana-12.3%2B-F46800?logo=grafana&logoColor=white)
![Oracle](https://img.shields.io/badge/Oracle-Database-C74634?logo=oracle&logoColor=white)
![Backend](https://img.shields.io/badge/Backend-Go-00ADD8?logo=go&logoColor=white)
![Frontend](https://img.shields.io/badge/Frontend-React%20%2B%20TypeScript-3178C6?logo=typescript&logoColor=white)
![License](https://img.shields.io/badge/License-Apache--2.0-green)

**Author:** Alpaslan Çetin

`custom-oracle-datasource`, Grafana için Oracle Database'e güvenli ve kontrollü şekilde bağlanan,
Go backend'li ve React/TypeScript arayüzlü bir datasource pluginidir.

Pluginin temel hedefi basit: Grafana dashboard'ları Oracle veritabanını yormadan çalışsın.
Bu yüzden sorgu doğrulama, Oracle tarafında satır limiti, kısa timeout, sınırlı connection pool,
eş zamanlı sorgu kontrolü, isteğe bağlı kısa süreli cache ve güvenli macro genişletme varsayılan
olarak gelir.

## Görsel Önizleme

**Datasource listesi ve Oracle ikonu**

![Oracle datasource list](docs/screenshots/datasource-list.png)

**Bağlantı, güvenlik limitleri ve connection pool ayarları**

![Oracle datasource settings](docs/screenshots/datasource-settings.png)

**Query editor, time filter macro ve Oracle yük koruma uyarısı**

![Oracle query editor](docs/screenshots/query-editor.png)

## Öne Çıkanlar

- Oracle Instant Client gerektirmez; backend saf Go `go-ora` sürücüsüyle çalışır.
- Sorgular yalnızca kullanıcı **Run/Refresh** yaptığında çalışır; editor yazarken Oracle'a istek gitmez.
- Password Grafana `secureJsonData` içinde saklanır; SQL text, bind value ve credential loglanmaz.
- `$__timeFilter(column)` macro'su bind variable üretir; tarih aralığı string olarak SQL'e gömülmez.
- Varsayılan timeout, row limit, concurrency ve pool limitleri Oracle yükünü kontrollü tutar.
- Kısa TTL cache, duplicate in-flight query merge ve fail-fast concurrency guard içerir.

## Hızlı Kurulum

Hazır dağıtım paketi:

```text
package/custom-oracle-datasource-1.0.0.zip
```

Linux üzerinde Grafana paket kurulumu kullanıyorsanız:

```bash
sudo unzip package/custom-oracle-datasource-1.0.0.zip -d /var/lib/grafana/plugins/
sudo chown -R grafana:grafana /var/lib/grafana/plugins/custom-oracle-datasource
sudo chmod +x /var/lib/grafana/plugins/custom-oracle-datasource/gpx_oracle_*
```

`/etc/grafana/grafana.ini` içine unsigned plugin iznini ekleyin:

```ini
[plugins]
allow_loading_unsigned_plugins = custom-oracle-datasource
```

Grafana'yı yeniden başlatın:

```bash
sudo systemctl restart grafana-server
```

Grafana arayüzünde **Connections -> Data sources -> Add data source -> Oracle** yolundan
datasource'u ekleyin ve **Save & Test** ile bağlantıyı doğrulayın.

Daha ayrıntılı Türkçe kurulum rehberi için [KURULUM.md](KURULUM.md) dosyasına bakın.

## Gereksinimler

| Bileşen | Gereksinim |
| --- | --- |
| Grafana | 12.3 veya üzeri |
| Oracle Database | 12c veya üzeri |
| Oracle client | Gerekmez |
| Ağ | Grafana backend sunucusundan Oracle listener'a erişim |
| Node.js | 22 veya üzeri, sadece geliştirme/build için |
| npm | 10.x, sadece geliştirme/build için |
| Go | Backend geliştirme/build için |

Plugin `sijms/go-ora` kullandığı için Oracle Instant Client kurulumu gerekmez.

## Paket İçeriği

Dağıtım ZIP'i açıldığında tek bir plugin klasörü oluşur:

```text
custom-oracle-datasource/
```

Önemli dosyalar:

| Dosya | Açıklama |
| --- | --- |
| `plugin.json` | Grafana plugin metadata dosyası |
| `module.js` | Derlenmiş frontend arayüzü |
| `gpx_oracle_linux_amd64` | Linux x86-64 backend binary |
| `gpx_oracle_linux_arm64` | Linux ARM64 backend binary |
| `gpx_oracle_linux_arm` | Linux ARM backend binary |
| `gpx_oracle_windows_amd64.exe` | Windows backend binary |
| `gpx_oracle_darwin_amd64` | macOS Intel backend binary |
| `gpx_oracle_darwin_arm64` | macOS Apple Silicon backend binary |
| `go_plugin_build_manifest` | Backend build manifesti |
| `img/logo.svg` | Plugin logosu |
| `README.md`, `CHANGELOG.md`, `LICENSE` | Paket içi dokümantasyon |

Grafana çalıştığı işletim sistemine uygun backend binary'yi kendisi seçer. Kullanılmayan binary'ler
pakette kalabilir; hedef ortamda yer kazanmak isterseniz sadece ilgili platform binary'sini bırakabilirsiniz.

## Kurulum Senaryoları

### Linux

Varsayılan plugin dizini genellikle `/var/lib/grafana/plugins` olur.

```bash
sudo unzip custom-oracle-datasource-1.0.0.zip -d /var/lib/grafana/plugins/
sudo chown -R grafana:grafana /var/lib/grafana/plugins/custom-oracle-datasource
sudo chmod +x /var/lib/grafana/plugins/custom-oracle-datasource/gpx_oracle_*
```

Unsigned plugin izni:

```ini
[plugins]
allow_loading_unsigned_plugins = custom-oracle-datasource
```

Servis restart:

```bash
sudo systemctl restart grafana-server
```

Kontrol:

```bash
grep -i "custom-oracle-datasource" /var/log/grafana/grafana.log | tail -20
```

### Docker Compose

ZIP'i localde açın:

```bash
unzip custom-oracle-datasource-1.0.0.zip -d ./plugins
```

Örnek compose:

```yaml
services:
  grafana:
    image: grafana/grafana:12.3.0
    ports:
      - "3000:3000"
    environment:
      GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS: custom-oracle-datasource
    volumes:
      - ./plugins/custom-oracle-datasource:/var/lib/grafana/plugins/custom-oracle-datasource
```

Çalıştırma:

```bash
docker compose up -d
```

Bu repo içindeki geliştirme compose dosyası da kullanılabilir:

```bash
copy .env.example .env
docker compose up --build
```

### Windows

1. ZIP'i `C:\Program Files\GrafanaLabs\grafana\data\plugins\` altına açın.
2. Son yolun şu şekilde olduğundan emin olun:

   ```text
   C:\Program Files\GrafanaLabs\grafana\data\plugins\custom-oracle-datasource\plugin.json
   ```

3. `conf\custom.ini` içine unsigned plugin iznini ekleyin:

   ```ini
   [plugins]
   allow_loading_unsigned_plugins = custom-oracle-datasource
   ```

4. Grafana Windows servisini yeniden başlatın.

## Data Source Ayarları

Grafana'da datasource oluştururken temel alanlar:

| Alan | Örnek | Açıklama |
| --- | --- | --- |
| Host | `oracle.company.local` | Oracle listener hostu |
| Port | `1521` | Oracle listener portu |
| Connect using | `Service Name` veya `SID` | Bağlantı tipi |
| Service Name / SID | `ORCLPDB1` | DBA'den alınan servis veya SID |
| Username | `grafana_ro` | Sadece okuma yetkili kullanıcı |
| Password | `********` | Grafana `secureJsonData` içinde saklar |

Varsayılan güvenlik ve performans limitleri:

| Ayar | Varsayılan | Üst Limit |
| --- | --- | --- |
| Query timeout | 30 saniye | 120 saniye |
| Max open connections | 5 | 20 |
| Max idle connections | 2 | 10 |
| Connection lifetime | 15 dakika | 120 dakika |
| Connection idle timeout | 5 dakika | 60 dakika |
| Max concurrent queries | 4 | 16 |
| Default row limit | 1.000 | 10.000 |
| Min query interval | 5 saniye | Datasource ayarı |
| Cache | Kapalı | 60 saniye TTL |

`Save & Test`, backend tarafında `SELECT 1 FROM DUAL` çalıştırır.

## Önerilen Oracle Yetkileri

Plugin SQL'i read-only doğrular, ancak asıl güvenlik veritabanı yetkilerinden başlamalıdır.
Dashboard için ayrı ve sadece okuma yetkili bir kullanıcı oluşturun:

```sql
CREATE USER grafana_ro IDENTIFIED BY "GucluBirSifre";
GRANT CREATE SESSION TO grafana_ro;
GRANT SELECT ON app_schema.app_metrics TO grafana_ro;
GRANT SELECT ON app_schema.app_events TO grafana_ro;
```

Her dashboard sorgusu için gereken tablo veya view'lara ayrı `SELECT` yetkisi verin. DBA, şema
sahibi veya geniş yetkili uygulama kullanıcısı kullanmayın.

## Sorgu Kullanımı

Örnek time series sorgusu:

```sql
SELECT sample_time, metric_name, value
FROM   app_metrics
WHERE  $__timeFilter(sample_time)
ORDER  BY sample_time
```

Grafana query editor ayarları:

| Ayar | Değer |
| --- | --- |
| Format | `Time series` |
| Time column | `SAMPLE_TIME` |
| Metric column | `METRIC_NAME` |

Desteklenen macro'lar:

| Macro | Açılım |
| --- | --- |
| `$__timeFilter(col)` | `col >= :grafana_from AND col <= :grafana_to` |
| `$__timeFrom()` | `:grafana_from` |
| `$__timeTo()` | `:grafana_to` |

Zaman değerleri string interpolation ile eklenmez; Oracle bind variable olarak gönderilir.

## Güvenlik ve Yük Koruması

- Yalnızca `SELECT` ve `WITH` sorguları kabul edilir.
- `INSERT`, `UPDATE`, `DELETE`, `MERGE`, `DROP`, `ALTER`, PL/SQL blokları ve çoklu statement reddedilir.
- `FOR UPDATE` ve `;` kullanımı engellenir.
- Satır limiti yoksa sorgu Oracle tarafında `FETCH FIRST n ROWS ONLY` ile sınırlandırılır.
- Query timeout dolunca Oracle sorgusu da context üzerinden iptal edilir.
- Eş zamanlı sorgu limiti dolarsa yeni sorgular kuyruğa yığılmadan hızlı hata alır.
- Aynı anda gelen aynı sorgular tek Oracle çalıştırmasına birleştirilir.
- Cache kapalı gelir; açılırsa kısa TTL ve bounded LRU kullanır.
- SQL text, bind value ve credential loglanmaz.
- Password sadece Grafana `secureJsonData` içinde tutulur.

## Provisioning

Datasource'u elle eklemek yerine provisioning ile tanımlayabilirsiniz.

1. `.env.example` dosyasını `.env` olarak kopyalayın.
2. Oracle bağlantı değerlerini doldurun.
3. `provisioning/datasources/datasources.yml` dosyasını Grafana provisioning dizinine bağlayın.

Örnek dashboard:

```text
provisioning/dashboards/oracle-sample-dashboard.json
```

## Geliştirme

Bağımlılıkları kurun:

```bash
npm install
```

Frontend watch build:

```bash
npm run dev
```

Production frontend build:

```bash
npm run build
```

Backend build:

```bash
mage -v build:linux
```

Grafana dev ortamı:

```bash
docker compose up --build
```

## Test ve Kontroller

Frontend testleri:

```bash
npm run test:ci
```

TypeScript kontrolü:

```bash
npm run typecheck
```

Lint:

```bash
npm run lint
```

Backend testleri:

```bash
go test ./...
go test -race ./...
go test -bench=. -benchmem ./pkg/...
```

E2E testleri:

```bash
npm run e2e
```

## Paket Üretimi

Önerilen sıra:

```bash
npm install
npm run build
mage -v build:linux
```

Backend'i tüm hedef platformlar için ürettiğinizde `dist/` içeriğini
`custom-oracle-datasource/` klasörü adıyla ZIP'leyin:

```bash
mkdir -p package
cp -R dist package/custom-oracle-datasource
cd package
zip -r custom-oracle-datasource-1.0.0.zip custom-oracle-datasource
```

Bu repoda `package/` ve `dist/` üretilmiş artifact olarak `.gitignore` içindedir. Kaynak kod
GitHub'a push edilir; release ZIP'i gerektiğinde GitHub Releases üzerinden ayrıca yayınlanmalıdır.

## Üretim Kontrol Listesi

- Read-only Oracle kullanıcısı kullanılıyor.
- Dashboard sorgularındaki tarih kolonları indeksli.
- Pool limitleri düşük tutuldu.
- Query timeout ve row limit yükseltilmediyse varsayılanlar kullanılıyor.
- Dashboard refresh aralığı Oracle yüküne göre makul.
- Shared dashboard sorguları `EXPLAIN PLAN` ile kontrol edildi.
- `SELECT *` yerine sadece gereken kolonlar seçiliyor.
- Geniş zaman aralıklarında SQL içinde aggregation kullanılıyor.
- Unsigned plugin izni sadece bu plugin ID'si için verildi.

## Lisans

Apache-2.0. Detay için [LICENSE](LICENSE) dosyasına bakın.
