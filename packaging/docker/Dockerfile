FROM busybox:1.37
ARG TARGETARCH
COPY kaiten-linux-${TARGETARCH} /kaiten
ENTRYPOINT ["sh", "-c", "install -m 755 /kaiten /out/kaiten && echo 'kaiten installed into the directory mounted at /out'"]
