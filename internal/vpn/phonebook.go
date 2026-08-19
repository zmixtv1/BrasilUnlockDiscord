package vpn

import "strings"

// entryTemplate e a secao do phonebook que descreve a conexao SSTP.
//
// O conteudo nao foi inventado: uma entrada foi criada com o cmdlet oficial
// Add-VpnConnection num Windows 11 e o rasphone.pbk resultante virou este
// template. Os campos que importam para o nosso caso sao:
//
//	VpnStrategy=5         usa somente SSTP (o cliente ja embutido no Windows)
//	IpPrioritizeRemote=1  rota padrao pelo tunel, sem isso o Discord nao passa
//	                      pela VPN e o programa inteiro perde o sentido
//	AuthRestrictions=512  MS-CHAPv2, que e o que os relays do VPN Gate aceitam
//	DataEncryption=256    o transporte ja e TLS; e o valor que o Windows grava
//
// O restante e preenchimento padrao mantido igual ao original para nao depender
// de suposicoes sobre defaults.
const entryTemplate = `[{{NAME}}]
Encoding=1
PBVersion=8
Type=2
AutoLogon=0
UseRasCredentials=1
LowDateTime=0
HighDateTime=0
DialParamsUID=0
Guid={{GUID}}
VpnStrategy=5
ExcludedProtocols=0
LcpExtensions=1
DataEncryption=256
SwCompression=0
NegotiateMultilinkAlways=0
SkipDoubleDialDialog=0
DialMode=0
OverridePref=15
RedialAttempts=0
RedialSeconds=60
IdleDisconnectSeconds=0
RedialOnLinkFailure=0
CallbackMode=0
CustomDialDll=
CustomDialFunc=
CustomRasDialDll=
ForceSecureCompartment=0
DisableIKENameEkuCheck=0
AuthenticateServer=0
ShareMsFilePrint=0
BindMsNetClient=1
SharedPhoneNumbers=0
GlobalDeviceSettings=0
PrerequisiteEntry=
PrerequisitePbk=
PreferredPort=VPN1-0
PreferredDevice=WAN Miniport (SSTP)
PreferredBps=0
PreferredHwFlow=0
PreferredProtocol=0
PreferredCompression=0
PreferredSpeaker=0
PreferredMdmProtocol=0
PreviewUserPw=0
PreviewDomain=0
PreviewPhoneNumber=0
ShowDialingProgress=0
ShowMonitorIconInTaskBar=0
CustomAuthKey=0
AuthRestrictions=512
IpPrioritizeRemote=1
IpInterfaceMetric=0
IpHeaderCompression=0
IpAddress=0.0.0.0
IpDnsAddress=0.0.0.0
IpDns2Address=0.0.0.0
IpWinsAddress=0.0.0.0
IpWins2Address=0.0.0.0
IpAssign=1
IpNameAssign=1
IpDnsFlags=0
IpNBTFlags=1
TcpWindowSize=0
UseFlags=2
IpSecFlags=0
IpDnsSuffix=
Ipv6Assign=1
Ipv6Address=::
Ipv6PrefixLength=0
Ipv6PrioritizeRemote=1
Ipv6InterfaceMetric=0
Ipv6NameAssign=1
Ipv6DnsAddress=::
Ipv6Dns2Address=::
Ipv6Prefix=0000000000000000
Ipv6InterfaceId=0000000000000000
DisableClassBasedDefaultRoute=0
DisableMobility=0
NetworkOutageTime=0
IDI=
IDR=
ImsConfig=0
IdiType=0
IdrType=0
ProvisionType=0
PreSharedKey=
CacheCredentials=0
NumCustomPolicy=0
NumEku=0
UseMachineRootCert=0
Disable_IKEv2_Fragmentation=0
PlumbIKEv2TSAsRoutes=0
NumServers=0
RouteVersion=1
NumRoutes=0
NumNrptRules=0
AutoTiggerCapable=0
NumAppIds=0
NumClassicAppIds=0
SecurityDescriptor=
ApnInfoProviderId=
ApnInfoUsername=
ApnInfoPassword=
ApnInfoAccessPoint=
ApnInfoAuthentication=1
ApnInfoCompression=0
DeviceComplianceEnabled=0
DeviceComplianceSsoEnabled=0
DeviceComplianceSsoEku=
DeviceComplianceSsoIssuer=
FlagsSet=0
Options=0
DisableDefaultDnsSuffixes=0
NumTrustedNetworks=0
NumDnsSearchSuffixes=0
PowershellCreatedProfile=0
ProxyFlags=0
ProxySettingsModified=0
ProvisioningAuthority=
AuthTypeOTP=0
GREKeyDefined=0
NumPerAppTrafficFilters=0
AlwaysOnCapable=0
DeviceTunnel=0
PrivateNetwork=0
ManagementApp=

NETCOMPONENTS=
ms_msclient=0
ms_server=0

MEDIA=rastapi
Port=VPN1-0
Device=WAN Miniport (SSTP)

DEVICE=vpn
PhoneNumber={{HOST}}
AreaCode=
CountryCode=0
CountryID=0
UseDialingRules=0
Comment=
FriendlyName=
LastSelectedPhone=0
PromoteAlternates=0
TryNextAlternateOnFail=1
`

// renderEntry monta a secao do phonebook. O arquivo usa CRLF.
func renderEntry(name, host, guid string) string {
	body := strings.NewReplacer(
		"{{NAME}}", name,
		"{{HOST}}", host,
		"{{GUID}}", guid,
	).Replace(entryTemplate)
	return strings.ReplaceAll(body, "\n", "\r\n")
}

// stripSection remove uma entrada do phonebook preservando todas as outras.
func stripSection(content, name string) string {
	out, _ := stripSections(content, func(s string) bool { return s == name })
	return out
}

// stripSectionsWithPrefix remove todas as entradas cujo nome comece com o
// prefixo, devolvendo tambem os nomes removidos.
//
// E o que permite limpar sobras de execucoes anteriores que nao terminaram
// direito, ja que cada tentativa de conexao usa um nome proprio.
func stripSectionsWithPrefix(content, prefix string) (string, []string) {
	return stripSections(content, func(s string) bool {
		return strings.HasPrefix(s, prefix)
	})
}

// stripSections remove as entradas cujo nome satisfaca match.
//
// No formato do arquivo, uma entrada comeca numa linha "[Nome]" e vai ate a
// proxima linha nesse formato. Os blocos internos (MEDIA=, DEVICE=, ...) nao
// abrem secao nova e por isso sao removidos junto, como deve ser.
func stripSections(content string, match func(name string) bool) (string, []string) {
	if content == "" {
		return "", nil
	}

	var removed []string
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	skipping := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			name := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
			skipping = match(name)
			if skipping {
				removed = append(removed, name)
			}
		}
		if !skipping {
			out = append(out, line)
		}
	}
	return strings.TrimLeft(strings.Join(out, "\n"), "\r\n"), removed
}
