FROM busybox:1.36
RUN adduser -D -u 10001 web
COPY site/ /www/
USER web
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
