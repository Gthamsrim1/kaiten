// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/allownet"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"gopkg.in/yaml.v3"
)

func (s *Service) parseAllowNet() error {
	if s.AllowNetNode.Kind == 0 {
		return nil
	}
	var names Strings
	if err := s.AllowNetNode.Decode(&names); err != nil {
		return err
	}
	if len(names) == 0 {
		return errors.New("allow_net is empty: list the sites to allow, such as github.com")
	}
	var err error
	if s.AllowNet, err = allownet.Parse(names); err != nil {
		return fmt.Errorf("allow_net: %s", strings.TrimPrefix(err.Error(), "--allow-net "))
	}
	if len(s.Ports) > 0 || (container.Config{ExtraHosts: s.ExtraHosts}).WantsHostGateway() {
		return errors.New("allow_net cannot be combined with ports or host-gateway")
	}
	return nil
}

func checkAllowNetKey(service string, body *yaml.Node) error {
	for i := 0; i+1 < len(body.Content); i += 2 {
		key := body.Content[i].Value
		plain := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(key))
		if key != "x-allow-net" && strings.TrimPrefix(plain, "x") == "allownet" {
			return fmt.Errorf("service %s: write %s as x-allow-net", service, key)
		}
	}
	return nil
}
