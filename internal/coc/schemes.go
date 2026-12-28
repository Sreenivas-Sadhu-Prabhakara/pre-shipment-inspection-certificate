package coc

// This is the ONE file that holds what the tool believes about each scheme:
// which items a consignment needs, every rate, fee limit and validity period
// shipped as a default, and the inspection firms it starts with. Each figure
// carries its source and the date it was checked. Every figure is editable in
// the interface and is shown as unconfirmed until the operator confirms it.
// A figure nobody could source is shipped empty, never guessed.

// ItemKind says how an item on a shipment file is completed.
type ItemKind string

const (
	KindStep       ItemKind = "step"        // done on a date; nothing expires
	KindCert       ItemKind = "certificate" // issued with a number and an expiry
	KindInspection ItemKind = "inspection"  // booked, then done
	KindReports    ItemKind = "reports"     // met by the test reports uploaded to the file
)

// Applies says whether an item is needed. "ask" items the operator answers per
// shipment; until answered, the shipment cannot read as ready.
const (
	AppliesYes = "yes"
	AppliesNo  = "no"
	AppliesAsk = "ask"
)

// ItemTemplate is one thing a consignment needs under a route.
type ItemTemplate struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Kind        ItemKind `json:"kind"`
	Applies     string   `json:"applies"`
	Why         string   `json:"why"`
	Validity    string   `json:"validity,omitempty"` // settings key used to estimate an expiry
	After       []string `json:"after,omitempty"`    // items that must be done on or before this one
	PerShipment bool     `json:"perShipment,omitempty"`
}

// Route is one way through a scheme.
type Route struct {
	Code  string         `json:"code"`
	Name  string         `json:"name"`
	Basis string         `json:"basis"`
	Items []ItemTemplate `json:"items"`
}

// Source is where a statement in this file came from.
type Source struct {
	URL     string `json:"url"`
	Note    string `json:"note"`
	Checked Date   `json:"checked"`
}

// Scheme is a destination's pre-shipment conformity programme.
type Scheme struct {
	Code        string   `json:"code"`
	Destination string   `json:"destination"`
	Name        string   `json:"name"`
	Authority   string   `json:"authority"`
	Summary     string   `json:"summary"`
	FirstStep   string   `json:"firstStep"`
	Sources     []Source `json:"sources"`
	Routes      []Route  `json:"routes"`
	HasFee      bool     `json:"hasFee"`
}

// Route lookup by code.
func (s Scheme) Route(code string) (Route, bool) {
	for _, r := range s.Routes {
		if r.Code == code {
			return r, true
		}
	}
	return Route{}, false
}

const lawCheck = Date("2026-12-22") // the date the catalog's law check read these sources

var (
	srcSGSKenya   = Source{URL: "https://www.sgs.com/en/news/2026/03/pca-2026-q1-three-year-kenyan-pvoc-contract-awarded-for-2026-2029-cycle", Note: "SGS (an inspection firm, not KEBS): new 2026-2029 contracts from 9 Feb 2026; fees 0.6% / 0.55% / 0.5% of FOB for Routes A / B / C, USD 300 minimum, USD 3,500 maximum, excluding lab tests, licensing and registration", Checked: lawCheck}
	srcSGSKenya2  = Source{URL: "https://www.sgs.com/en/news/2026/02/kenya-renews-mandate-for-pre-export-verification-of-conformity-services", Note: "SGS: Kenya renewed the PVoC mandate; India and the Philippines remain in the programme", Checked: lawCheck}
	srcDHLKenya   = Source{URL: "https://www.dhl.com/discover/en-ke/logistics-advice/import-export-advice/importing-into-kenya--when-kebs-certification-is-required", Note: "DHL: Route A inspects and tests every consignment; Route B registers the product; Route C licenses the manufacturer. Sources disagree on registration and licence validity, so none is shipped", Checked: "2026-12-29"}
	srcSONNSW     = Source{URL: "https://son.gov.ng/2026/03/31/mandatory-migration-of-soncap-and-import-permit-processes-to-the-national-single-window-nsw-platform/", Note: "SON: since 27 Mar 2026 Product Certificate and SONCAP Certificate applications start on the National Single Window; certificates are activated there for Form M, PAAR and cargo clearance", Checked: lawCheck}
	srcSONFAQ     = Source{URL: "https://son.gov.ng/helpie_faq/is-it-possible-to-use-one-soncap-certificate-to-clear-multiple-consignments/", Note: "SON: a SONCAP Certificate covers a single PAAR consignment and is issued to one entity", Checked: "2026-12-29"}
	srcPCTypes    = Source{URL: "https://www.intertek.com.mx/siteassets/_media/soncap-nigeria-programme-guide.pdf", Note: "Product Certificate types (unregistered, registered, licensed) and their validity, six months to one year, as inspection firms describe them; found in search results, not confirmed on SON's own site, so no validity is shipped", Checked: "2026-12-29"}
	srcIntertekNG = Source{URL: "https://www.intertek.com/news/2026/intertek-appointed-by-the-standards-organisation-of-nigeria-son-to-deliver-soncap-conformity-assessment-services/", Note: "Intertek: appointed by SON in 2026 to deliver SONCAP conformity assessment", Checked: lawCheck}
	srcSGSSaudi   = Source{URL: "https://www.sgs.com/en/news/2026/12/pca-2026-q4-understanding-saudi-arabias-product-importer-declaration-requirements", Note: "SGS: Product/Importer Declaration valid 60 days, approved on the industry ministry's platform, needed before the shipment certificate for listed HS codes (list widened, latest August 2026)", Checked: lawCheck}
	srcHQTSSaudi  = Source{URL: "https://www.hqts.com/saber-certificate-guide/", Note: "HQTS (an inspection firm): Product Certificate of Conformity valid 1 year; one Shipment Certificate per consignment", Checked: lawCheck}
)

// Schemes are the three programmes this tool knows. Any other destination gets
// "no scheme in this tool's data", never "nothing needed".
var Schemes = []Scheme{
	{
		Code: "kenya-pvoc", Destination: "Kenya", Name: "PVoC — Pre-Export Verification of Conformity",
		Authority: "Kenya Bureau of Standards (KEBS), through appointed inspection firms",
		Summary:   "Goods need a Certificate of Conformity issued in the country of export before they ship. The route decides how much is checked per consignment.",
		FirstStep: "Apply to one of KEBS's appointed PVoC inspection firms for the exporting country.",
		Sources:   []Source{srcSGSKenya2, srcSGSKenya, srcDHLKenya},
		HasFee:    true,
		Routes: []Route{
			{Code: "A", Name: "Route A — every consignment inspected and tested", Basis: "Open to any exporter and any product.", Items: []ItemTemplate{
				{Key: "application", Label: "Application lodged with your PVoC firm", Kind: KindStep, Applies: AppliesYes, Why: "The firm opens the file for this consignment."},
				{Key: "reports", Label: "Test reports for this consignment", Kind: KindReports, Applies: AppliesYes, Why: "Route A tests every consignment against the Kenyan standard."},
				{Key: "inspection", Label: "Physical inspection", Kind: KindInspection, Applies: AppliesYes, Why: "Route A inspects every consignment before it ships."},
				{Key: "coc", Label: "Certificate of Conformity (this consignment)", Kind: KindCert, Applies: AppliesYes, Why: "Issued per consignment before shipment.", After: []string{"application", "inspection"}, PerShipment: true},
			}},
			{Code: "B", Name: "Route B — product registration", Basis: "For frequent shipments of the same products; the product is registered with the firm.", Items: []ItemTemplate{
				{Key: "registration", Label: "Product registration", Kind: KindCert, Applies: AppliesYes, Why: "Registration covers the product, not the consignment.", Validity: "kenya-pvoc.registration.validity"},
				{Key: "application", Label: "Application lodged with your PVoC firm", Kind: KindStep, Applies: AppliesYes, Why: "The firm opens the file for this consignment."},
				{Key: "reports", Label: "Test reports for this consignment", Kind: KindReports, Applies: AppliesAsk, Why: "Whether this consignment needs fresh tests depends on your firm and the registration."},
				{Key: "inspection", Label: "Physical inspection", Kind: KindInspection, Applies: AppliesAsk, Why: "Under Route B only some consignments are inspected, and KEBS has changed that share before: ask your firm."},
				{Key: "coc", Label: "Certificate of Conformity (this consignment)", Kind: KindCert, Applies: AppliesYes, Why: "Issued per consignment before shipment.", After: []string{"registration", "application", "inspection"}, PerShipment: true},
			}},
			{Code: "C", Name: "Route C — manufacturer licensing", Basis: "For manufacturers with a licensed product and factory audit.", Items: []ItemTemplate{
				{Key: "licence", Label: "Product licence", Kind: KindCert, Applies: AppliesYes, Why: "The licence covers the manufacturer's product, not the consignment.", Validity: "kenya-pvoc.licence.validity"},
				{Key: "application", Label: "Application lodged with your PVoC firm", Kind: KindStep, Applies: AppliesYes, Why: "The firm opens the file for this consignment."},
				{Key: "reports", Label: "Test reports for this consignment", Kind: KindReports, Applies: AppliesAsk, Why: "Whether this consignment needs fresh tests depends on your firm and the licence."},
				{Key: "inspection", Label: "Physical inspection", Kind: KindInspection, Applies: AppliesAsk, Why: "Under Route C only some consignments are inspected, and KEBS has changed that share before: ask your firm."},
				{Key: "coc", Label: "Certificate of Conformity (this consignment)", Kind: KindCert, Applies: AppliesYes, Why: "Issued per consignment before shipment.", After: []string{"licence", "application", "inspection"}, PerShipment: true},
			}},
		},
	},
	{
		Code: "nigeria-soncap", Destination: "Nigeria", Name: "SONCAP — SON Conformity Assessment Programme",
		Authority: "Standards Organisation of Nigeria (SON), through accredited inspection firms",
		Summary:   "A Product Certificate covers the product; a SONCAP Certificate covers one PAAR consignment. Both are generated on the SON Portal by the accredited firm and must then be activated on the National Single Window.",
		FirstStep: "Start the application on Nigeria's National Single Window, nsw.gov.ng (mandatory since 27 March 2026).",
		Sources:   []Source{srcSONNSW, srcSONFAQ, srcIntertekNG, srcPCTypes},
		Routes:    nigeriaRoutes(),
	},
	{
		Code: "saudi-saber", Destination: "Saudi Arabia", Name: "SABER — SASO product and shipment certificates",
		Authority: "Saudi Standards, Metrology and Quality Organization (SASO), on the SABER platform",
		Summary:   "Three separate items: a Product Certificate of Conformity (about a year), a Product/Importer Declaration for listed HS codes (60 days, approved on the industry ministry's platform), and one Shipment Certificate per consignment.",
		FirstStep: "Ask your Saudi importer whether the HS code is on the Product/Importer Declaration list, and register the product on SABER.",
		Sources:   []Source{srcSGSSaudi, srcHQTSSaudi},
		Routes: []Route{
			{Code: "SABER", Name: "SABER product and shipment certificates", Basis: "One route; the importer declaration applies only to listed HS codes.", Items: []ItemTemplate{
				{Key: "pcoc", Label: "Product Certificate of Conformity", Kind: KindCert, Applies: AppliesYes, Why: "Covers the product; valid about a year.", Validity: "saudi-saber.pcoc.validity"},
				{Key: "reports", Label: "Test reports", Kind: KindReports, Applies: AppliesAsk, Why: "Whether reports are needed depends on the technical regulation for the product."},
				{Key: "pid", Label: "Product/Importer Declaration (approved)", Kind: KindCert, Applies: AppliesAsk, Why: "Needed for listed HS codes before the shipment certificate; valid 60 days.", Validity: "saudi-saber.pid.validity"},
				{Key: "inspection", Label: "Inspection for the shipment certificate", Kind: KindInspection, Applies: AppliesAsk, Why: "Some products need a physical check before the shipment certificate: ask your firm."},
				{Key: "scoc", Label: "Shipment Certificate of Conformity (this consignment)", Kind: KindCert, Applies: AppliesYes, Why: "One per consignment.", Validity: "saudi-saber.scoc.validity", After: []string{"pcoc", "pid", "inspection"}, PerShipment: true},
			}},
		},
	},
}

func nigeriaRoutes() []Route {
	tail := func(reports string, pcValidity string) []ItemTemplate {
		return []ItemTemplate{
			{Key: "nsw", Label: "Application started on the National Single Window (nsw.gov.ng)", Kind: KindStep, Applies: AppliesYes, Why: "Mandatory starting point since 27 March 2026."},
			{Key: "reports", Label: "Test reports for the product", Kind: KindReports, Applies: reports, Why: "The accredited firm reviews them before issuing the Product Certificate."},
			{Key: "pc", Label: "Product Certificate (generated on the SON Portal)", Kind: KindCert, Applies: AppliesYes, Why: "Covers the product.", Validity: pcValidity, After: []string{"nsw"}},
			{Key: "pc-nsw", Label: "Product Certificate activated on the National Single Window", Kind: KindStep, Applies: AppliesYes, Why: "Needed for Form M.", After: []string{"pc"}},
			{Key: "inspection", Label: "Pre-shipment inspection", Kind: KindInspection, Applies: AppliesYes, Why: "The firm inspects the consignment before issuing the SONCAP Certificate."},
			{Key: "sc", Label: "SONCAP Certificate (this consignment)", Kind: KindCert, Applies: AppliesYes, Why: "Covers a single PAAR consignment only.", Validity: "nigeria-soncap.sc.validity", After: []string{"pc", "inspection"}, PerShipment: true},
			{Key: "sc-nsw", Label: "SONCAP Certificate activated on the National Single Window", Kind: KindStep, Applies: AppliesYes, Why: "Needed for PAAR and cargo clearance.", After: []string{"sc"}},
		}
	}
	return []Route{
		{Code: "PC-UNREG", Name: "Unregistered product (Product Certificate by conformity verification)", Basis: "The product is not registered or licensed; it is assessed for this certificate.", Items: tail(AppliesYes, "nigeria-soncap.pc-unreg.validity")},
		{Code: "PC-REG", Name: "Registered product", Basis: "The product is registered with the accredited firm.", Items: tail(AppliesAsk, "nigeria-soncap.pc-reg.validity")},
		{Code: "PC-LIC", Name: "Licensed product", Basis: "The manufacturer holds a licence for the product.", Items: tail(AppliesAsk, "nigeria-soncap.pc-lic.validity")},
	}
}

// SchemeByCode finds a scheme.
func SchemeByCode(code string) (Scheme, bool) {
	for _, s := range Schemes {
		if s.Code == code {
			return s, true
		}
	}
	return Scheme{}, false
}

// SchemeForDestination finds the scheme for a destination name.
func SchemeForDestination(destination string) (Scheme, bool) {
	for _, s := range Schemes {
		if s.Destination == destination {
			return s, true
		}
	}
	return Scheme{}, false
}

// Units of a setting.
const (
	UnitBP    = "bp"    // basis points of FOB value: 60 = 0.60%
	UnitCents = "cents" // US cents
	UnitDays  = "days"
)

func v(n int64) *int64 { return &n }

// DefaultSettings are the editable figures. A nil Value is one nobody could
// source: the operator must type it from their own papers.
func DefaultSettings() []Setting {
	sgs, hq, saudi := srcSGSKenya.URL, srcHQTSSaudi.URL, srcSGSSaudi.URL
	return []Setting{
		{Key: "kenya-pvoc.fee.A", Scheme: "kenya-pvoc", Label: "PVoC fee, Route A", Unit: UnitBP, Value: v(60), Source: sgs, SourceDate: "2026-02-09", Note: "One source only (SGS). Check current rules."},
		{Key: "kenya-pvoc.fee.B", Scheme: "kenya-pvoc", Label: "PVoC fee, Route B", Unit: UnitBP, Value: v(55), Source: sgs, SourceDate: "2026-02-09", Note: "One source only (SGS). Check current rules."},
		{Key: "kenya-pvoc.fee.C", Scheme: "kenya-pvoc", Label: "PVoC fee, Route C", Unit: UnitBP, Value: v(50), Source: sgs, SourceDate: "2026-02-09", Note: "One source only (SGS). Check current rules."},
		{Key: "kenya-pvoc.fee.min", Scheme: "kenya-pvoc", Label: "PVoC fee minimum", Unit: UnitCents, Value: v(300_00), Source: sgs, SourceDate: "2026-02-09", Note: "Excludes lab tests, licensing and registration. One source only."},
		{Key: "kenya-pvoc.fee.max", Scheme: "kenya-pvoc", Label: "PVoC fee maximum", Unit: UnitCents, Value: v(3500_00), Source: sgs, SourceDate: "2026-02-09", Note: "Excludes lab tests, licensing and registration. One source only."},
		{Key: "kenya-pvoc.registration.validity", Scheme: "kenya-pvoc", Label: "Route B registration validity", Unit: UnitDays, Note: "Not shipped: sources disagree. Type the expiry printed on your registration, or set this from your firm's terms."},
		{Key: "kenya-pvoc.licence.validity", Scheme: "kenya-pvoc", Label: "Route C licence validity", Unit: UnitDays, Note: "Not shipped: sources disagree (one year and three years both published). Set it from your licence."},
		{Key: "kenya-pvoc.report.maxage", Scheme: "kenya-pvoc", Label: "Oldest test report your firm accepts", Unit: UnitDays, Note: "Not shipped. Ask your firm; until set, report age is not checked."},
		{Key: "nigeria-soncap.pc-unreg.validity", Scheme: "nigeria-soncap", Label: "Product Certificate validity, unregistered product", Unit: UnitDays, Note: "Not shipped: published figures differ (six months is often quoted). Set it from your certificate."},
		{Key: "nigeria-soncap.pc-reg.validity", Scheme: "nigeria-soncap", Label: "Product Certificate validity, registered product", Unit: UnitDays, Note: "Not shipped: published figures differ (twelve months is often quoted). Set it from your certificate."},
		{Key: "nigeria-soncap.pc-lic.validity", Scheme: "nigeria-soncap", Label: "Product Certificate validity, licensed product", Unit: UnitDays, Note: "Not shipped. Set it from your certificate."},
		{Key: "nigeria-soncap.sc.validity", Scheme: "nigeria-soncap", Label: "SONCAP Certificate validity", Unit: UnitDays, Note: "Not shipped. It covers one PAAR consignment; type the expiry printed on it, if any."},
		{Key: "nigeria-soncap.report.maxage", Scheme: "nigeria-soncap", Label: "Oldest test report your firm accepts", Unit: UnitDays, Note: "Not shipped. Ask your firm; until set, report age is not checked."},
		{Key: "saudi-saber.pcoc.validity", Scheme: "saudi-saber", Label: "Product Certificate of Conformity validity", Unit: UnitDays, Value: v(365), Source: hq, SourceDate: "not stated in the source", Note: "\"1 year\" from an inspection firm's guide. Check current rules."},
		{Key: "saudi-saber.pid.validity", Scheme: "saudi-saber", Label: "Product/Importer Declaration validity", Unit: UnitDays, Value: v(60), Source: saudi, SourceDate: "not stated in the source", Note: "From an inspection firm's note. Check current rules."},
		{Key: "saudi-saber.scoc.validity", Scheme: "saudi-saber", Label: "Shipment Certificate validity", Unit: UnitDays, Note: "NOT SETTLED: a September 2026 SASO notice (90 days in a search result) could not be opened. Set it yourself or type the printed expiry."},
		{Key: "saudi-saber.report.maxage", Scheme: "saudi-saber", Label: "Oldest test report your firm accepts", Unit: UnitDays, Note: "Not shipped. Ask your firm; until set, report age is not checked."},
		{Key: "plan.margin", Scheme: "", Label: "Warn when sailing is this close", Unit: UnitDays, Value: v(21), Source: "", SourceDate: "", Note: "Your own planning margin, not a rule."},
	}
}

// DefaultBodies are the inspection firms the tool starts with, each with the
// page that names it. The list is the operator's to keep current.
func DefaultBodies() []Body {
	return []Body{
		{ID: "kenya-sgs", Scheme: "kenya-pvoc", Name: "SGS", Status: BodyListed, Source: srcSGSKenya.URL, CheckedOn: lawCheck, Note: "Named in SGS's own announcement of the 2026-2029 contracts. Ask KEBS which firm covers India or the Philippines."},
		{ID: "nigeria-intertek", Scheme: "nigeria-soncap", Name: "Intertek", Status: BodyListed, Source: srcIntertekNG.URL, CheckedOn: lawCheck, Note: "Appointed by SON in 2026."},
		{ID: "nigeria-bv", Scheme: "nigeria-soncap", Name: "Bureau Veritas", Status: BodyWithdrawn, Source: "", CheckedOn: lawCheck, Note: "A notice posted 5 August 2026 says it withdrew from SONCAP. The notice itself was not opened by this tool's authors."},
	}
}
