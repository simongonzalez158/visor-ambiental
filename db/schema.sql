--
-- PostgreSQL database dump
--

\restrict SMCAf4KLkIEOKsO5HckxgFr3SABAtn5sX2g6lvCL4x9J6sAEfxWuJaKaHoKF01E

-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--

CREATE SCHEMA public;


--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON SCHEMA public IS 'standard public schema';


--
-- Name: estado_punto; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.estado_punto AS ENUM (
    'PENDIENTE',
    'APROBADO',
    'RECHAZADO',
    'DENUNCIADO'
);


--
-- Name: estado_usuario; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.estado_usuario AS ENUM (
    'PENDIENTE',
    'HABILITADO',
    'BLOQUEADO',
    'RECHAZADO'
);


--
-- Name: rol_usuario; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.rol_usuario AS ENUM (
    'USI',
    'ADM'
);


--
-- Name: tipo_geometria; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.tipo_geometria AS ENUM (
    'Punto',
    'Transecta',
    'Área'
);


--
-- Name: handle_new_user(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.handle_new_user() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    AS $$
BEGIN
  INSERT INTO public.perfiles (id, email, nombre, apellido, nro_documento, institucion, rol, estado)
  VALUES (
    NEW.id,
    NEW.email,
    COALESCE(NEW.raw_user_meta_data->>'nombre', split_part(NEW.email, '@', 1)),
    COALESCE(NEW.raw_user_meta_data->>'apellido', ''),
    COALESCE(NEW.raw_user_meta_data->>'nro_documento', ''),
    COALESCE(NEW.raw_user_meta_data->>'institucion', ''),
    'USI',
    'PENDIENTE'
  );
  RETURN NEW;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: avistamientos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.avistamientos (
    id integer NOT NULL,
    punto_id integer NOT NULL,
    fecha date NOT NULL,
    descripcion text NOT NULL,
    nro_taxones integer,
    creado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: avistamientos_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.avistamientos_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: avistamientos_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.avistamientos_id_seq OWNED BY public.avistamientos.id;


--
-- Name: cargas_masivas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cargas_masivas (
    id integer NOT NULL,
    usuario_id uuid NOT NULL,
    nombre_archivo text NOT NULL,
    cantidad_registros integer DEFAULT 0 NOT NULL,
    creado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: cargas_masivas_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.cargas_masivas_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: cargas_masivas_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.cargas_masivas_id_seq OWNED BY public.cargas_masivas.id;


--
-- Name: categorias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.categorias (
    id integer NOT NULL,
    nombre text NOT NULL,
    descripcion text
);


--
-- Name: categorias_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.categorias_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: categorias_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.categorias_id_seq OWNED BY public.categorias.id;


--
-- Name: denuncias_punto; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.denuncias_punto (
    id integer NOT NULL,
    punto_id integer NOT NULL,
    usuario_id uuid NOT NULL,
    motivo text NOT NULL,
    creado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: denuncias_punto_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.denuncias_punto_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: denuncias_punto_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.denuncias_punto_id_seq OWNED BY public.denuncias_punto.id;


--
-- Name: ecorregiones; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ecorregiones (
    id integer NOT NULL,
    nombre text NOT NULL,
    hectareas numeric,
    geom extensions.geometry(MultiPolygon,4326) NOT NULL,
    source_id text
);


--
-- Name: historial_estados_punto; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.historial_estados_punto (
    id integer NOT NULL,
    punto_id integer NOT NULL,
    estado_anterior public.estado_punto,
    estado_nuevo public.estado_punto NOT NULL,
    usuario_id uuid NOT NULL,
    motivo text,
    creado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: historial_estados_punto_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.historial_estados_punto_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: historial_estados_punto_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.historial_estados_punto_id_seq OWNED BY public.historial_estados_punto.id;


--
-- Name: limites_salta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.limites_salta (
    id integer NOT NULL,
    nprov text NOT NULL,
    geom extensions.geometry(MultiPolygon,4326) NOT NULL
);


--
-- Name: limites_salta_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.limites_salta_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: limites_salta_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.limites_salta_id_seq OWNED BY public.limites_salta.id;


--
-- Name: perfiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.perfiles (
    id uuid NOT NULL,
    email text NOT NULL,
    nombre text NOT NULL,
    apellido text NOT NULL,
    nro_documento text NOT NULL,
    institucion text NOT NULL,
    foto_url text,
    rol public.rol_usuario DEFAULT 'USI'::public.rol_usuario NOT NULL,
    estado public.estado_usuario DEFAULT 'PENDIENTE'::public.estado_usuario NOT NULL,
    ultimo_acceso timestamp with time zone,
    creado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: puntos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.puntos (
    id integer NOT NULL,
    titulo text NOT NULL,
    descripcion text NOT NULL,
    institucion text NOT NULL,
    fuente text NOT NULL,
    web text NOT NULL,
    ano text,
    mes text,
    tipo_geo public.tipo_geometria DEFAULT 'Punto'::public.tipo_geometria NOT NULL,
    geom extensions.geometry(Geometry,4326) NOT NULL,
    altura numeric,
    nro_taxones integer,
    categoria_id integer NOT NULL,
    subcategoria_id integer NOT NULL,
    ecorregion_id integer NOT NULL,
    usuario_id uuid NOT NULL,
    carga_masiva_id integer,
    estado public.estado_punto DEFAULT 'PENDIENTE'::public.estado_punto NOT NULL,
    motivo_rechazo text,
    creado_en timestamp with time zone DEFAULT now() NOT NULL,
    actualizado_en timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: puntos_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.puntos_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: puntos_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.puntos_id_seq OWNED BY public.puntos.id;


--
-- Name: subcategorias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.subcategorias (
    id integer NOT NULL,
    categoria_id integer NOT NULL,
    nombre text NOT NULL,
    color_hex text DEFAULT '#10B981'::text
);


--
-- Name: subcategorias_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.subcategorias_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: subcategorias_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.subcategorias_id_seq OWNED BY public.subcategorias.id;


--
-- Name: avistamientos id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.avistamientos ALTER COLUMN id SET DEFAULT nextval('public.avistamientos_id_seq'::regclass);


--
-- Name: cargas_masivas id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cargas_masivas ALTER COLUMN id SET DEFAULT nextval('public.cargas_masivas_id_seq'::regclass);


--
-- Name: categorias id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.categorias ALTER COLUMN id SET DEFAULT nextval('public.categorias_id_seq'::regclass);


--
-- Name: denuncias_punto id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.denuncias_punto ALTER COLUMN id SET DEFAULT nextval('public.denuncias_punto_id_seq'::regclass);


--
-- Name: historial_estados_punto id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.historial_estados_punto ALTER COLUMN id SET DEFAULT nextval('public.historial_estados_punto_id_seq'::regclass);


--
-- Name: limites_salta id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.limites_salta ALTER COLUMN id SET DEFAULT nextval('public.limites_salta_id_seq'::regclass);


--
-- Name: puntos id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos ALTER COLUMN id SET DEFAULT nextval('public.puntos_id_seq'::regclass);


--
-- Name: subcategorias id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.subcategorias ALTER COLUMN id SET DEFAULT nextval('public.subcategorias_id_seq'::regclass);


--
-- Name: avistamientos avistamientos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.avistamientos
    ADD CONSTRAINT avistamientos_pkey PRIMARY KEY (id);


--
-- Name: cargas_masivas cargas_masivas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cargas_masivas
    ADD CONSTRAINT cargas_masivas_pkey PRIMARY KEY (id);


--
-- Name: categorias categorias_nombre_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.categorias
    ADD CONSTRAINT categorias_nombre_key UNIQUE (nombre);


--
-- Name: categorias categorias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.categorias
    ADD CONSTRAINT categorias_pkey PRIMARY KEY (id);


--
-- Name: denuncias_punto denuncias_punto_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.denuncias_punto
    ADD CONSTRAINT denuncias_punto_pkey PRIMARY KEY (id);


--
-- Name: ecorregiones ecorregiones_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ecorregiones
    ADD CONSTRAINT ecorregiones_pkey PRIMARY KEY (id);


--
-- Name: historial_estados_punto historial_estados_punto_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.historial_estados_punto
    ADD CONSTRAINT historial_estados_punto_pkey PRIMARY KEY (id);


--
-- Name: limites_salta limites_salta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.limites_salta
    ADD CONSTRAINT limites_salta_pkey PRIMARY KEY (id);


--
-- Name: perfiles perfiles_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfiles
    ADD CONSTRAINT perfiles_email_key UNIQUE (email);


--
-- Name: perfiles perfiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfiles
    ADD CONSTRAINT perfiles_pkey PRIMARY KEY (id);


--
-- Name: puntos puntos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_pkey PRIMARY KEY (id);


--
-- Name: subcategorias subcategorias_categoria_id_nombre_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.subcategorias
    ADD CONSTRAINT subcategorias_categoria_id_nombre_key UNIQUE (categoria_id, nombre);


--
-- Name: subcategorias subcategorias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.subcategorias
    ADD CONSTRAINT subcategorias_pkey PRIMARY KEY (id);


--
-- Name: ecorregiones_source_id_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX ecorregiones_source_id_key ON public.ecorregiones USING btree (source_id);


--
-- Name: idx_ecorregiones_geom; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ecorregiones_geom ON public.ecorregiones USING gist (geom);


--
-- Name: idx_limites_salta_geom; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_limites_salta_geom ON public.limites_salta USING gist (geom);


--
-- Name: idx_puntos_estado; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_puntos_estado ON public.puntos USING btree (estado);


--
-- Name: idx_puntos_geom; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_puntos_geom ON public.puntos USING gist (geom);


--
-- Name: avistamientos avistamientos_punto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.avistamientos
    ADD CONSTRAINT avistamientos_punto_id_fkey FOREIGN KEY (punto_id) REFERENCES public.puntos(id) ON DELETE CASCADE;


--
-- Name: cargas_masivas cargas_masivas_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cargas_masivas
    ADD CONSTRAINT cargas_masivas_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.perfiles(id);


--
-- Name: denuncias_punto denuncias_punto_punto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.denuncias_punto
    ADD CONSTRAINT denuncias_punto_punto_id_fkey FOREIGN KEY (punto_id) REFERENCES public.puntos(id) ON DELETE CASCADE;


--
-- Name: denuncias_punto denuncias_punto_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.denuncias_punto
    ADD CONSTRAINT denuncias_punto_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.perfiles(id);


--
-- Name: historial_estados_punto historial_estados_punto_punto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.historial_estados_punto
    ADD CONSTRAINT historial_estados_punto_punto_id_fkey FOREIGN KEY (punto_id) REFERENCES public.puntos(id) ON DELETE CASCADE;


--
-- Name: historial_estados_punto historial_estados_punto_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.historial_estados_punto
    ADD CONSTRAINT historial_estados_punto_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.perfiles(id);


--
-- Name: perfiles perfiles_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfiles
    ADD CONSTRAINT perfiles_id_fkey FOREIGN KEY (id) REFERENCES auth.users(id) ON DELETE CASCADE;


--
-- Name: puntos puntos_carga_masiva_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_carga_masiva_id_fkey FOREIGN KEY (carga_masiva_id) REFERENCES public.cargas_masivas(id);


--
-- Name: puntos puntos_categoria_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_categoria_id_fkey FOREIGN KEY (categoria_id) REFERENCES public.categorias(id);


--
-- Name: puntos puntos_ecorregion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_ecorregion_id_fkey FOREIGN KEY (ecorregion_id) REFERENCES public.ecorregiones(id);


--
-- Name: puntos puntos_subcategoria_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_subcategoria_id_fkey FOREIGN KEY (subcategoria_id) REFERENCES public.subcategorias(id);


--
-- Name: puntos puntos_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.puntos
    ADD CONSTRAINT puntos_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.perfiles(id);


--
-- Name: subcategorias subcategorias_categoria_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.subcategorias
    ADD CONSTRAINT subcategorias_categoria_id_fkey FOREIGN KEY (categoria_id) REFERENCES public.categorias(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict SMCAf4KLkIEOKsO5HckxgFr3SABAtn5sX2g6lvCL4x9J6sAEfxWuJaKaHoKF01E

