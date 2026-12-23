# Static simulation only. No node software, daemon credentials or build secrets.
FROM nginx:stable-alpine
LABEL org.opencontainers.image.title="Orbit" \
      org.opencontainers.image.description="Browser simulation of Bitcoin, Monero and XRP Ledger node activity" \
      org.opencontainers.image.source="https://github.com/Outlain/orbit" \
      org.opencontainers.image.licenses="MIT"
COPY deploy/nginx.conf /etc/nginx/nginx.conf
COPY frontend/ /srv/orbit/
COPY LICENSE NOTICE.md /usr/share/doc/orbit/
USER nginx
EXPOSE 8080
ENTRYPOINT ["nginx", "-g", "daemon off;"]
