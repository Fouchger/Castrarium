# syntax=docker/dockerfile:1

FROM node:latest AS dev
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm install
COPY . .
EXPOSE 5173
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]

FROM dev AS build
RUN npm run build

FROM nginx:latest AS production
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
