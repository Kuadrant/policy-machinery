//go:build unit

package machinery

import (
	"slices"
	"testing"

	"github.com/samber/lo"
	core "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"
)

// TestGatewayAPITopology tests for a simplified topology of Gateway API resources without section names,
// i.e. where HTTPRoutes are not expanded to link from Listeners, and Policy TargetRefs are not of
// LocalPolicyTargetReferenceWithSectionName kind.
//
// This results in a topology with the following scheme:
//
//	GatewayClass -> Gateway -> HTTPRoute -> Service
//	                        ∟> GRPCRoute ⤴
//	                        ∟> TCPRoute  ⤴
//	                        ∟> TLSRoute  ⤴
//	                        ∟> UDPRoute  ⤴
func TestGatewayAPITopology(t *testing.T) {
	testCases := []struct {
		name          string
		targetables   GatewayAPIResources
		policies      []Policy
		expectedLinks map[string][]string
	}{
		{
			name: "empty",
		},
		{
			name: "single node",
			targetables: GatewayAPIResources{
				GatewayClasses: []*gwapiv1.GatewayClass{BuildGatewayClass()},
			},
		},
		{
			name: "one of each kind",
			targetables: GatewayAPIResources{
				GatewayClasses: []*gwapiv1.GatewayClass{BuildGatewayClass()},
				Gateways:       []*gwapiv1.Gateway{BuildGateway()},
				HTTPRoutes:     []*gwapiv1.HTTPRoute{BuildHTTPRoute()},
				GRPCRoutes:     []*gwapiv1.GRPCRoute{BuildGRPCRoute()},
				TCPRoutes:      []*gwapiv1.TCPRoute{BuildTCPRoute()},
				TLSRoutes:      []*gwapiv1.TLSRoute{BuildTLSRoute()},
				UDPRoutes:      []*gwapiv1.UDPRoute{BuildUDPRoute()},
				Services:       []*core.Service{BuildService()},
			},
			policies: []Policy{buildPolicy()},
			expectedLinks: map[string][]string{
				"my-gateway-class": {"my-gateway"},
				"my-gateway":       {"my-http-route", "my-grpc-route", "my-tcp-route", "my-tls-route", "my-udp-route"},
				"my-grpc-route":    {"my-service"},
				"my-http-route":    {"my-service"},
				"my-tcp-route":     {"my-service"},
				"my-tls-route":     {"my-service"},
				"my-udp-route":     {"my-service"},
			},
		},
		{
			name:        "complex topology",
			targetables: BuildComplexGatewayAPITopology(),
			expectedLinks: map[string][]string{
				"gatewayclass-1": {"gateway-1", "gateway-2", "gateway-3"},
				"gatewayclass-2": {"gateway-4", "gateway-5"},
				"gateway-1":      {"http-route-1", "http-route-2"},
				"gateway-2":      {"http-route-2", "http-route-3"},
				"gateway-3":      {"udp-route-1", "tls-route-1"},
				"gateway-4":      {"tls-route-1", "tcp-route-1"},
				"gateway-5":      {"grpc-route-1"},
				"grpc-route-1":   {"service-7"},
				"http-route-1":   {"service-1", "service-2"},
				"http-route-2":   {"service-3"},
				"http-route-3":   {"service-3"},
				"udp-route-1":    {"service-3", "service-4"},
				"tls-route-1":    {"service-5"},
				"tcp-route-1":    {"service-5", "service-6"},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gatewayClasses := lo.Map(tc.targetables.GatewayClasses, func(gatewayClass *gwapiv1.GatewayClass, _ int) *GatewayClass {
				return &GatewayClass{GatewayClass: gatewayClass}
			})
			gateways := lo.Map(tc.targetables.Gateways, func(gateway *gwapiv1.Gateway, _ int) *Gateway { return &Gateway{Gateway: gateway} })
			httpRoutes := lo.Map(tc.targetables.HTTPRoutes, func(httpRoute *gwapiv1.HTTPRoute, _ int) *HTTPRoute { return &HTTPRoute{HTTPRoute: httpRoute} })
			grpcRoutes := lo.Map(tc.targetables.GRPCRoutes, func(grpcRoute *gwapiv1.GRPCRoute, _ int) *GRPCRoute { return &GRPCRoute{GRPCRoute: grpcRoute} })
			tcpRoutes := lo.Map(tc.targetables.TCPRoutes, func(tcpRoute *gwapiv1.TCPRoute, _ int) *TCPRoute { return &TCPRoute{TCPRoute: tcpRoute} })
			tlsRoutes := lo.Map(tc.targetables.TLSRoutes, func(tlsRoute *gwapiv1.TLSRoute, _ int) *TLSRoute { return &TLSRoute{TLSRoute: tlsRoute} })
			udpRoutes := lo.Map(tc.targetables.UDPRoutes, func(updRoute *gwapiv1.UDPRoute, _ int) *UDPRoute { return &UDPRoute{UDPRoute: updRoute} })
			services := lo.Map(tc.targetables.Services, func(service *core.Service, _ int) *Service { return &Service{Service: service} })

			topology, err := NewTopology(
				WithTargetables(gatewayClasses...),
				WithTargetables(gateways...),
				WithTargetables(httpRoutes...),
				WithTargetables(services...),
				WithTargetables(grpcRoutes...),
				WithTargetables(tcpRoutes...),
				WithTargetables(tlsRoutes...),
				WithTargetables(udpRoutes...),
				WithLinks(
					LinkGatewayClassToGatewayFunc(gatewayClasses),
					LinkGatewayToHTTPRouteFunc(gateways),
					LinkGatewayToGRPCRouteFunc(gateways),
					LinkGatewayToTCPRouteFunc(gateways),
					LinkGatewayToTLSRouteFunc(gateways),
					LinkGatewayToUDPRouteFunc(gateways),
					LinkHTTPRouteToServiceFunc(httpRoutes, false),
					LinkGRPCRouteToServiceFunc(grpcRoutes, false),
					LinkTCPRouteToServiceFunc(tcpRoutes, false),
					LinkTLSRouteToServiceFunc(tlsRoutes, false),
					LinkUDPRouteToServiceFunc(udpRoutes, false),
				),
				WithPolicies(tc.policies...),
			)

			if err != nil {
				t.Fatalf("Unexpected error: %s", err)
			}

			links := make(map[string][]string)
			for _, root := range topology.Targetables().Roots() {
				linksFromTargetable(topology, root, links)
			}
			for from, tos := range links {
				expectedTos := tc.expectedLinks[from]
				slices.Sort(expectedTos)
				slices.Sort(tos)
				if !slices.Equal(expectedTos, tos) {
					t.Errorf("expected links from %s to be %v, got %v", from, expectedTos, tos)
				}
			}

			SaveToOutputDir(t, topology.ToDot(), "../tests/out", ".dot")
		})
	}
}

// TestGatewayAPITopologyWithSectionNames tests for a topology of Gateway API resources where Gateways, HTTPRoutes
// and Services are expanded to include their named sections as targetables in the topology.
//
// This results in a topology with the following scheme:
//
//	GatewayClass -> Gateway -> Listener -> HTTPRoute -> HTTPRouteRule -> Service -> ServicePort
//	                                                                  ∟> ServicePort <- Service
func TestGatewayAPITopologyWithSectionNames(t *testing.T) {
	testCases := []struct {
		name          string
		targetables   GatewayAPIResources
		policies      []Policy
		expectedLinks map[string][]string
	}{
		{
			name: "one of each kind",
			targetables: GatewayAPIResources{
				GatewayClasses: []*gwapiv1.GatewayClass{BuildGatewayClass()},
				Gateways:       []*gwapiv1.Gateway{BuildGateway()},
				HTTPRoutes:     []*gwapiv1.HTTPRoute{BuildHTTPRoute()},
				GRPCRoutes:     []*gwapiv1.GRPCRoute{BuildGRPCRoute()},
				TCPRoutes:      []*gwapiv1.TCPRoute{BuildTCPRoute()},
				TLSRoutes:      []*gwapiv1.TLSRoute{BuildTLSRoute()},
				UDPRoutes:      []*gwapiv1.UDPRoute{BuildUDPRoute()},
				Services:       []*core.Service{BuildService()},
			},
			policies: []Policy{buildPolicy()},
			expectedLinks: map[string][]string{
				"my-gateway-class":       {"my-gateway"},
				"my-gateway":             {"my-gateway#my-listener"},
				"my-gateway#my-listener": {"my-http-route", "my-grpc-route", "my-tcp-route", "my-tls-route", "my-udp-route"},
				"my-grpc-route":          {"my-grpc-route#rule-1"},
				"my-grpc-route#rule-1":   {"my-service"},
				"my-http-route":          {"my-http-route#rule-1"},
				"my-http-route#rule-1":   {"my-service"},
				"my-tcp-route":           {"my-tcp-route#rule-1"},
				"my-tcp-route#rule-1":    {"my-service"},
				"my-tls-route":           {"my-tls-route#rule-1"},
				"my-tls-route#rule-1":    {"my-service"},
				"my-udp-route":           {"my-udp-route#rule-1"},
				"my-udp-route#rule-1":    {"my-service"},
				"my-service":             {"my-service#http"},
			},
		},
		{
			name: "policies with section names",
			targetables: GatewayAPIResources{
				Gateways: []*gwapiv1.Gateway{BuildGateway(func(gateway *gwapiv1.Gateway) {
					gateway.Spec.Listeners[0].Name = "http"
					gateway.Spec.Listeners = append(gateway.Spec.Listeners, gwapiv1.Listener{
						Name:     "https",
						Port:     443,
						Protocol: "HTTPS",
					})
				})},
			},
			policies: []Policy{
				buildPolicy(func(policy *TestPolicy) {
					policy.Name = "my-policy-1"
					policy.Spec.TargetRef = gwapiv1.LocalPolicyTargetReferenceWithSectionName{
						LocalPolicyTargetReference: gwapiv1.LocalPolicyTargetReference{
							Group: gwapiv1.GroupName,
							Kind:  "Gateway",
							Name:  "my-gateway",
						},
						SectionName: ptr.To(gwapiv1.SectionName("http")),
					}
				}),
				buildPolicy(func(policy *TestPolicy) {
					policy.Name = "my-policy-2"
					policy.Spec.TargetRef = gwapiv1.LocalPolicyTargetReferenceWithSectionName{
						LocalPolicyTargetReference: gwapiv1.LocalPolicyTargetReference{
							Group: gwapiv1.GroupName,
							Kind:  "Gateway",
							Name:  "my-gateway",
						},
						SectionName: ptr.To(gwapiv1.SectionName("https")),
					}
				}),
			},
			expectedLinks: map[string][]string{
				"my-gateway": {"my-gateway#http", "my-gateway#https"},
			},
		},
		{
			name: "routes with experimental name field",
			targetables: GatewayAPIResources{
				GatewayClasses: []*gwapiv1.GatewayClass{BuildGatewayClass()},
				Gateways:       []*gwapiv1.Gateway{BuildGateway()},
				HTTPRoutes: []*gwapiv1.HTTPRoute{
					BuildHTTPRoute(func(route *gwapiv1.HTTPRoute) {
						route.Spec.Rules = []gwapiv1.HTTPRouteRule{
							{
								Name:        ptr.To(gwapiv1.SectionName("auth-required")),
								BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
							},
							{
								Name:        ptr.To(gwapiv1.SectionName("public-access")),
								BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
							},
						}
					}),
				},
				GRPCRoutes: []*gwapiv1.GRPCRoute{
					BuildGRPCRoute(func(route *gwapiv1.GRPCRoute) {
						route.Spec.Rules = []gwapiv1.GRPCRouteRule{
							{
								Name:        ptr.To(gwapiv1.SectionName("streaming")),
								BackendRefs: []gwapiv1.GRPCBackendRef{BuildGRPCBackendRef()},
							},
						}
					}),
				},
				TCPRoutes: []*gwapiv1.TCPRoute{
					BuildTCPRoute(func(route *gwapiv1.TCPRoute) {
						route.Spec.Rules = []gwapiv1.TCPRouteRule{
							{
								Name:        ptr.To(gwapiv1.SectionName("tcp-primary")),
								BackendRefs: []gwapiv1.BackendRef{BuildBackendRef()},
							},
						}
					}),
				},
				TLSRoutes: []*gwapiv1.TLSRoute{
					BuildTLSRoute(func(route *gwapiv1.TLSRoute) {
						route.Spec.Rules = []gwapiv1.TLSRouteRule{
							{
								Name:        ptr.To(gwapiv1.SectionName("tls-passthrough")),
								BackendRefs: []gwapiv1.BackendRef{BuildBackendRef()},
							},
						}
					}),
				},
				UDPRoutes: []*gwapiv1.UDPRoute{
					BuildUDPRoute(func(route *gwapiv1.UDPRoute) {
						route.Spec.Rules = []gwapiv1.UDPRouteRule{
							{
								Name:        ptr.To(gwapiv1.SectionName("udp-main")),
								BackendRefs: []gwapiv1.BackendRef{BuildBackendRef()},
							},
						}
					}),
				},
				Services: []*core.Service{BuildService()},
			},
			expectedLinks: map[string][]string{
				"my-gateway-class":             {"my-gateway"},
				"my-gateway":                   {"my-gateway#my-listener"},
				"my-gateway#my-listener":       {"my-http-route", "my-grpc-route", "my-tcp-route", "my-tls-route", "my-udp-route"},
				"my-http-route":                {"my-http-route#auth-required", "my-http-route#public-access"},
				"my-http-route#auth-required":  {"my-service"},
				"my-http-route#public-access":  {"my-service"},
				"my-grpc-route":                {"my-grpc-route#streaming"},
				"my-grpc-route#streaming":      {"my-service"},
				"my-tcp-route":                 {"my-tcp-route#tcp-primary"},
				"my-tcp-route#tcp-primary":     {"my-service"},
				"my-tls-route":                 {"my-tls-route#tls-passthrough"},
				"my-tls-route#tls-passthrough": {"my-service"},
				"my-udp-route":                 {"my-udp-route#udp-main"},
				"my-udp-route#udp-main":        {"my-service"},
				"my-service":                   {"my-service#http"},
			},
		},
		{
			name:        "complex topology",
			targetables: BuildComplexGatewayAPITopology(),
			expectedLinks: map[string][]string{
				"gatewayclass-1":       {"gateway-1", "gateway-2", "gateway-3"},
				"gatewayclass-2":       {"gateway-4", "gateway-5"},
				"gateway-1":            {"gateway-1#listener-1", "gateway-1#listener-2"},
				"gateway-2":            {"gateway-2#listener-1"},
				"gateway-3":            {"gateway-3#listener-1", "gateway-3#listener-2"},
				"gateway-4":            {"gateway-4#listener-1", "gateway-4#listener-2"},
				"gateway-5":            {"gateway-5#listener-1"},
				"gateway-1#listener-1": {"http-route-1"},
				"gateway-1#listener-2": {"http-route-1", "http-route-2"},
				"gateway-2#listener-1": {"http-route-2", "http-route-3"},
				"gateway-3#listener-1": {"udp-route-1", "tls-route-1"},
				"gateway-3#listener-2": {"udp-route-1", "tls-route-1"},
				"gateway-4#listener-1": {"tls-route-1", "tcp-route-1"},
				"gateway-4#listener-2": {"tls-route-1", "tcp-route-1"},
				"gateway-5#listener-1": {"grpc-route-1"},
				"grpc-route-1":         {"grpc-route-1#rule-1"},
				"grpc-route-1#rule-1":  {"service-7"},
				"http-route-1":         {"http-route-1#rule-1", "http-route-1#rule-2"},
				"http-route-2":         {"http-route-2#rule-1"},
				"http-route-3":         {"http-route-3#rule-1"},
				"udp-route-1":          {"udp-route-1#rule-1", "udp-route-1#rule-2"},
				"http-route-1#rule-1":  {"service-1"},
				"http-route-1#rule-2":  {"service-2"},
				"http-route-2#rule-1":  {"service-3#port-1"},
				"http-route-3#rule-1":  {"service-3#port-1"},
				"udp-route-1#rule-1":   {"service-3#port-2"},
				"udp-route-1#rule-2":   {"service-4#port-1"},
				"tls-route-1":          {"tls-route-1#rule-1", "tls-route-1#rule-2"},
				"tls-route-1#rule-1":   {"service-5"},
				"tls-route-1#rule-2":   {"service-5"},
				"tcp-route-1":          {"tcp-route-1#rule-1", "tcp-route-1#rule-2"},
				"tcp-route-1#rule-1":   {"service-5", "service-6"},
				"tcp-route-1#rule-2":   {"service-6#port-1"},
				"service-1":            {"service-1#port-1", "service-1#port-2"},
				"service-2":            {"service-2#port-1"},
				"service-3":            {"service-3#port-1", "service-3#port-2"},
				"service-4":            {"service-4#port-1"},
				"service-5":            {"service-5#port-1"},
				"service-6":            {"service-6#port-1"},
				"service-7":            {"service-7#port-1"},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			topology, err := NewGatewayAPITopology(
				WithGatewayClasses(tc.targetables.GatewayClasses...),
				WithGateways(tc.targetables.Gateways...),
				ExpandGatewayListeners(),
				WithHTTPRoutes(tc.targetables.HTTPRoutes...),
				ExpandHTTPRouteRules(),
				WithGRPCRoutes(tc.targetables.GRPCRoutes...),
				ExpandGRPCRouteRules(),
				WithTCPRoutes(tc.targetables.TCPRoutes...),
				ExpandTCPRouteRules(),
				WithTLSRoutes(tc.targetables.TLSRoutes...),
				ExpandTLSRouteRules(),
				WithServices(tc.targetables.Services...),
				WithUDPRoutes(tc.targetables.UDPRoutes...),
				ExpandUDPRouteRules(),
				ExpandServicePorts(),
				WithGatewayAPITopologyPolicies(tc.policies...),
			)

			if err != nil {
				t.Fatalf("Unexpected error: %s", err)
			}

			links := make(map[string][]string)
			for _, root := range topology.Targetables().Roots() {
				linksFromTargetable(topology, root, links)
			}
			for from, tos := range links {
				expectedTos := tc.expectedLinks[from]
				slices.Sort(expectedTos)
				slices.Sort(tos)
				if !slices.Equal(expectedTos, tos) {
					t.Errorf("expected links from %s to be %v, got %v", from, expectedTos, tos)
				}
			}

			SaveToOutputDir(t, topology.ToDot(), "../tests/out", ".dot")
		})
	}
}

// TestRouteRuleNameHandling tests that route rules use the experimental Name field when present,
// and fall back to auto-generated names when absent.
func TestRouteRuleNameHandling(t *testing.T) {
	t.Run("HTTPRouteRule with explicit name", func(t *testing.T) {
		httpRoute := &HTTPRoute{
			HTTPRoute: BuildHTTPRoute(func(route *gwapiv1.HTTPRoute) {
				route.Spec.Rules = []gwapiv1.HTTPRouteRule{
					{
						Name:        ptr.To(gwapiv1.SectionName("custom-name")),
						BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
					},
				}
			}),
		}
		rules := HTTPRouteRulesFromHTTPRouteFunc(httpRoute, 0)
		if len(rules) != 1 {
			t.Fatalf("expected 1 rule, got %d", len(rules))
		}
		if rules[0].Name != "custom-name" {
			t.Errorf("expected rule name to be 'custom-name', got '%s'", rules[0].Name)
		}
	})

	t.Run("HTTPRouteRule without explicit name", func(t *testing.T) {
		httpRoute := &HTTPRoute{
			HTTPRoute: BuildHTTPRoute(),
		}
		rules := HTTPRouteRulesFromHTTPRouteFunc(httpRoute, 0)
		if len(rules) != 1 {
			t.Fatalf("expected 1 rule, got %d", len(rules))
		}
		if rules[0].Name != "rule-1" {
			t.Errorf("expected rule name to be 'rule-1', got '%s'", rules[0].Name)
		}
	})

	t.Run("GRPCRouteRule with explicit name", func(t *testing.T) {
		grpcRoute := &GRPCRoute{
			GRPCRoute: BuildGRPCRoute(func(route *gwapiv1.GRPCRoute) {
				route.Spec.Rules = []gwapiv1.GRPCRouteRule{
					{
						Name:        ptr.To(gwapiv1.SectionName("streaming-rule")),
						BackendRefs: []gwapiv1.GRPCBackendRef{BuildGRPCBackendRef()},
					},
				}
			}),
		}
		rules := GRPCRouteRulesFromGRPCRouteRule(grpcRoute, 0)
		if len(rules) != 1 {
			t.Fatalf("expected 1 rule, got %d", len(rules))
		}
		if rules[0].Name != "streaming-rule" {
			t.Errorf("expected rule name to be 'streaming-rule', got '%s'", rules[0].Name)
		}
	})

	t.Run("TCPRouteRule with explicit name", func(t *testing.T) {
		tcpRoute := &TCPRoute{
			TCPRoute: BuildTCPRoute(func(route *gwapiv1.TCPRoute) {
				route.Spec.Rules = []gwapiv1.TCPRouteRule{
					{
						Name:        ptr.To(gwapiv1.SectionName("tcp-main")),
						BackendRefs: []gwapiv1.BackendRef{BuildBackendRef()},
					},
				}
			}),
		}
		rules := TCPRouteRulesFromTCPRouteFunc(tcpRoute, 0)
		if len(rules) != 1 {
			t.Fatalf("expected 1 rule, got %d", len(rules))
		}
		if rules[0].Name != "tcp-main" {
			t.Errorf("expected rule name to be 'tcp-main', got '%s'", rules[0].Name)
		}
	})

	t.Run("multiple rules with mixed naming", func(t *testing.T) {
		httpRoute := &HTTPRoute{
			HTTPRoute: BuildHTTPRoute(func(route *gwapiv1.HTTPRoute) {
				route.Spec.Rules = []gwapiv1.HTTPRouteRule{
					{
						Name:        ptr.To(gwapiv1.SectionName("first")),
						BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
					},
					{
						// No name - should get auto-generated
						BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
					},
					{
						Name:        ptr.To(gwapiv1.SectionName("third")),
						BackendRefs: []gwapiv1.HTTPBackendRef{BuildHTTPBackendRef()},
					},
				}
			}),
		}
		rules := HTTPRouteRulesFromHTTPRouteFunc(httpRoute, 0)
		if len(rules) != 3 {
			t.Fatalf("expected 3 rules, got %d", len(rules))
		}
		if rules[0].Name != "first" {
			t.Errorf("expected first rule name to be 'first', got '%s'", rules[0].Name)
		}
		if rules[1].Name != "rule-2" {
			t.Errorf("expected second rule name to be 'rule-2', got '%s'", rules[1].Name)
		}
		if rules[2].Name != "third" {
			t.Errorf("expected third rule name to be 'third', got '%s'", rules[2].Name)
		}
	})
}

func TestLinkListenerToHTTPRouteFuncWithParentRefPort(t *testing.T) {
	gateway := &Gateway{Gateway: BuildGateway(func(g *gwapiv1.Gateway) {
		g.Spec.Listeners = []gwapiv1.Listener{
			{Name: "http", Port: 80, Protocol: "HTTP"},
			{Name: "https", Port: 443, Protocol: "HTTPS"},
			{Name: "api", Port: 443, Protocol: "HTTPS", Hostname: ptr.To(gwapiv1.Hostname("api.example.com"))},
		}
	})}
	listeners := ListenersFromGatewayFunc(gateway, 0)

	testCases := []struct {
		name        string
		parentRef   gwapiv1.ParentReference
		expectedIDs []string
	}{
		{
			name:        "port only",
			parentRef:   gwapiv1.ParentReference{Name: "my-gateway", Port: ptr.To(gwapiv1.PortNumber(443))},
			expectedIDs: []string{"https", "api"},
		},
		{
			name:        "port and section name",
			parentRef:   gwapiv1.ParentReference{Name: "my-gateway", SectionName: ptr.To(gwapiv1.SectionName("http")), Port: ptr.To(gwapiv1.PortNumber(443))},
			expectedIDs: []string{},
		},
		{
			name:        "port with no listener",
			parentRef:   gwapiv1.ParentReference{Name: "my-gateway", Port: ptr.To(gwapiv1.PortNumber(8080))},
			expectedIDs: []string{},
		},
		{
			name:        "no port",
			parentRef:   gwapiv1.ParentReference{Name: "my-gateway"},
			expectedIDs: []string{"http", "https", "api"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			route := &HTTPRoute{HTTPRoute: BuildHTTPRoute(func(r *gwapiv1.HTTPRoute) {
				r.Spec.ParentRefs = []gwapiv1.ParentReference{tc.parentRef}
			})}
			linked := LinkListenerToHTTPRouteFunc([]*Gateway{gateway}, listeners).Func(route)
			names := lo.Map(linked, func(o Object, _ int) string { return string(o.(*Listener).Name) })
			if !slices.Equal(names, tc.expectedIDs) {
				t.Errorf("linked listeners = %v, want %v", names, tc.expectedIDs)
			}
		})
	}
}
