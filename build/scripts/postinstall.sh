#!/bin/bash

set -e

APP_NAME="nimoos-kvm"
CONF_FILE="/etc/nimoos/${APP_NAME}.conf"
CONF_SAMPLE="/etc/nimoos/${APP_NAME}.conf.sample"

echo "Configuring ${APP_NAME}..."

if [ ! -f "${CONF_FILE}" ]; then
    echo "Creating config file from sample..."
    cp "${CONF_SAMPLE}" "${CONF_FILE}"
fi

mkdir -p /var/lib/nimoos/kvm
mkdir -p /var/run/nimoos
mkdir -p /var/log/nimoos

chown -R root:root /etc/nimoos
chmod 755 /etc/nimoos

if command -v systemctl >/dev/null 2>&1; then
    echo "Enabling ${APP_NAME} service..."
    systemctl daemon-reload
    systemctl enable "${APP_NAME}" --quiet
fi

echo "✅ ${APP_NAME} configured successfully."