package templates

type PointOption struct {
	ID   int
	Name string
}

type PointUser struct {
	ID   string
	Name string
}

type PointSubcategory struct {
	ID         int
	Name       string
	CategoryID int
}

type PointFormData struct {
	ID             int
	Titulo         string
	Descripcion    string
	TipoGeo        string
	Altura         string
	Fuente         string
	Web            string
	Institucion    string
	Mes            string
	Ano            string
	Lat            string
	Lng            string
	CategoriaID    int
	SubcategoriaID int
	Categories     []PointOption
	Subcategories  []PointSubcategory
	Errors         map[string]string
	Message        string
	Action         string
	ReadOnly       bool
	Avistamientos  []PointSighting
}

type PointSighting struct {
	Fecha       string
	Descripcion string
	NroTaxones  string
}

type PointsListData struct {
	Items         []PointListItem
	State         string
	CategoriaID   int
	SubcatID      int
	EcoregionID   int
	UsuarioID     string
	Desde         string
	Hasta         string
	Query         string
	Page          int
	Pages         int
	Total         int
	Admin         bool
	Categories    []PointOption
	Subcategories []PointSubcategory
	Ecoregions    []PointOption
	Users         []PointUser
	PreviousURL   string
	NextURL       string
}

type PointListItem struct {
	ID           int
	Titulo       string
	Categoria    string
	Subcategoria string
	Estado       string
	CreadoEn     string
	Autor        string
	Owner        bool
	CanEdit      bool
	CanDelete    bool
	CanReport    bool
}

type PointDetailData struct {
	PointListItem
	Message        string
	Descripcion    string
	TipoGeo        string
	Lat            float64
	Lng            float64
	Ecoregion      string
	Altura         string
	Fuente         string
	Web            string
	Mes            string
	Ano            string
	Institucion    string
	CanModerate    bool
	CanAddSighting bool
	Avistamientos  []PointSighting
	Timeline       []PointTimeline
	LastReport     string
}

type PointTimeline struct {
	Anterior string
	Nuevo    string
	Motivo   string
	Usuario  string
	Fecha    string
}
