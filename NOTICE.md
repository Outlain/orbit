# Third-party material

Orbit code and documentation are available under the [MIT License](LICENSE).

- **Inter** is bundled as `frontend/font.woff2`. Copyright 2016 The Inter Project Authors. See the [SIL Open Font License 1.1](frontend/font-license.txt) and [Inter project](https://github.com/rsms/inter).
- **Map samples** in `earth.js` and `countries.js` derive from [Natural Earth](https://www.naturalearthdata.com/about/terms-of-use/) data distributed with QGIS. Natural Earth data is in the public domain. The Vatican City country marker references [the IANA time zone database](https://www.iana.org/time-zones). These approximate points are for visualization only.
- **Network names and symbols** identify the supported protocols. This project is independent and unaffiliated with those networks.
- The container bundles a Go executable built with [these dependencies](go.mod), including [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite). The Go and linked module license notices are included under `/usr/share/doc/orbit/licenses/` in the image. The Linux agent release includes the notices in `notices.tar.gz`.
- Orbit uses the [MaxMind DB reader](https://github.com/oschwald/maxminddb-golang) with an optional, operator-supplied database. Obtain and maintain your own licensed database. No geolocation database is redistributed.
