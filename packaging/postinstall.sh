#!/bin/sh
if [ -f /etc/apparmor.d/kaiten ] && command -v apparmor_parser >/dev/null 2>&1 && [ -d /sys/kernel/security/apparmor ]; then
	apparmor_parser -r /etc/apparmor.d/kaiten || true
fi
echo "kaiten installed. Run 'kaiten doctor' as your user to check rootless setup (subuid ranges, user namespaces)."
