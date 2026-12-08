# Build the portal and serve it next to the API on one origin.
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN VITE_AUTH_MODE=oidc \
    VITE_OIDC_ISSUER=/auth/realms/main \
    VITE_OIDC_CLIENT_ID=iam-admin-web \
    npm run build

FROM nginx:1.27-alpine
COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
