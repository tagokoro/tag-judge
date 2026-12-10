# AWS does not publish a prebuilt image, so build one from the official package.
# https://docs.aws.amazon.com/emulator/latest/userguide/
FROM public.ecr.aws/amazonlinux/amazonlinux:2023-minimal

ARG TARGETARCH
RUN case "$TARGETARCH" in \
      arm64) arch=aarch64 ;; \
      amd64|"") arch=x86_64 ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL -o /tmp/aws-emulator.rpm \
      "https://downloads.aws.com/aws-emulator/packages/aws-emulator/LTS/latest/aws-emulator-${arch}.rpm" \
 && rpm -i /tmp/aws-emulator.rpm \
 && rm /tmp/aws-emulator.rpm \
 && mkdir -p /home/emulator \
 && chown 1000 /home/emulator

USER 1000
ENV HOME=/home/emulator
EXPOSE 9297
ENTRYPOINT ["aws-emulator", "-b", "0.0.0.0"]
