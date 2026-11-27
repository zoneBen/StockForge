# TLS 证书目录

将证书放在本目录，文件名固定为：

- `fullchain.pem`：服务器证书 + 中间证书链
- `privkey.pem`：私钥

`deploy/docker-compose.yml` 以只读方式挂载本目录到 `/etc/nginx/certs`。
**证书与私钥已被 `.gitignore` 忽略，禁止提交。**

## 局域网自签示例

```bash
cd deploy/nginx/certs
openssl req -x509 -nodes -days 825 -newkey rsa:2048 \
  -keyout privkey.pem -out fullchain.pem \
  -subj "/CN=stockforge.local" \
  -addext "subjectAltName=DNS:stockforge.local,IP:192.168.1.10"
chmod 600 privkey.pem
```

客户端需信任该证书（或改用内部 CA 签发的证书）。生产环境建议使用 ACME/企业 CA。
