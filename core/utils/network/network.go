package network

import (
	"net"
	"sync"

	"github.com/treeyh/soc-go-common/core/logger"
)

var (
	_localIpOnce sync.Once
	_localIp     = ""
	log          = logger.Logger()
)

func GetIntranetIp() string {
	_localIpOnce.Do(func() {
		ifaces, err := net.Interfaces()
		if err != nil {
			log.Error(err)
			_localIp = "127.0.0.1"
			return
		}

		var fallback string
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, address := range addrs {
				ipNet, ok := address.(*net.IPNet)
				if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || ip4.IsLinkLocalUnicast() {
					continue
				}
				if ip4.IsPrivate() {
					_localIp = ip4.String()
					return
				}
				if fallback == "" {
					fallback = ip4.String()
				}
			}
		}

		if fallback != "" {
			_localIp = fallback
			return
		}
		_localIp = "127.0.0.1"
	})

	return _localIp
}
