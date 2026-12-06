import { useEffect, useState } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { useTranslation } from "react-i18next";
import {
  PhoneCall,
  Mail,
  Lock,
  Eye,
  EyeOff,
  Loader2,
  MessageCircle,
  BarChart3,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { useAuth } from "@/stores/auth";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ForgotPasswordDialog } from "@/components/auth/ForgotPasswordDialog";

const BULLET_ICONS = [MessageCircle, PhoneCall, BarChart3, ShieldCheck];

export const LoginPage = () => {
  const { t } = useTranslation();
  const bullets = (t("pages.login.bullets", { returnObjects: true, defaultValue: [] }) as string[]) || [];
  const user = useAuth((s) => s.user);
  const loading = useAuth((s) => s.loading);
  const login = useAuth((s) => s.login);
  const refresh = useAuth((s) => s.refresh);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [forgotOpen, setForgotOpen] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    void refresh();
  }, [refresh]);

  if (user) return <Navigate to="/chats" replace />;

  // Enquanto o servidor nao diz se ja existe sessao, nao mostrar o formulario:
  // abrir a mesma URL em outra aba tem que reaproveitar o acesso que ja existe,
  // em vez de piscar um login que a pessoa preenche por reflexo — era assim que
  // a segunda aba derrubava a primeira.
  if (loading) {
    return (
      <div className="flex h-screen items-center justify-center">
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      </div>
    );
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !password) return;
    setSubmitting(true);
    try {
      await login(email.trim(), password);
      toast.success(t("pages.login.welcomeToast", { defaultValue: "Bem-vindo!" }));
      navigate("/chats", { replace: true });
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      toast.error(t("pages.login.loginFailedToast", { defaultValue: "Falha no login" }), { description: msg });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="relative min-h-dvh overflow-hidden bg-background">
      {/* Ambient background */}
      <div className="pointer-events-none absolute inset-0 -z-10">
        <div className="absolute -top-24 -left-24 h-[420px] w-[420px] rounded-full bg-primary/25 blur-3xl" />
        <div className="absolute top-1/3 -right-32 h-[520px] w-[520px] rounded-full bg-cyan-400/20 blur-3xl" />
        <div className="absolute bottom-0 left-1/3 h-[380px] w-[380px] rounded-full bg-sky-500/15 blur-3xl" />
      </div>

      <div className="mx-auto grid min-h-dvh w-full max-w-6xl grid-cols-1 items-center gap-8 px-4 py-8 lg:grid-cols-2 lg:gap-12 lg:px-8">
        {/* Brand / marketing panel */}
        <aside className="relative hidden overflow-hidden rounded-3xl border agv-hero-panel p-10 text-primary-foreground shadow-2xl lg:flex lg:h-[640px] lg:flex-col lg:justify-between">
          <div className="pointer-events-none absolute inset-0 opacity-30 mix-blend-overlay [background-image:radial-gradient(circle_at_20%_20%,white_0,transparent_40%),radial-gradient(circle_at_80%_60%,white_0,transparent_35%)]" />

          <div className="relative z-10 flex items-center gap-3">
            <img src="/agv-logo.png" alt="Universo AGV Proteção Veicular" className="h-14 w-auto agv-logo-glow" />
          </div>

          <div className="relative z-10 space-y-5">
            <h2 className="text-3xl font-semibold leading-tight tracking-tight">
              <span className="agv-display">CRM do Consultor</span>{" "}
              <span className="agv-neon-text">Universo AGV</span>
            </h2>
            <ul className="space-y-3 text-sm">
              {["Leads do WhatsApp em tempo real", "Funil: cotação, vistoria e adesão", "Follow-up e respostas rápidas", "Seus dados no seu computador"].map((bullet, i) => {
                const Icon = BULLET_ICONS[i % BULLET_ICONS.length];
                return (
                  <li key={i} className="flex items-start gap-3">
                    <Icon className="mt-0.5 h-4 w-4 opacity-90" />
                    <span>{bullet}</span>
                  </li>
                );
              })}
            </ul>
          </div>

          <div className="relative z-10 flex items-center gap-2 text-xs opacity-80">
            <Sparkles className="h-3.5 w-3.5" />
            <span>Proteção Veicular · universoagv.com.br</span>
          </div>
        </aside>

        {/* Login card */}
        <div className="mx-auto w-full max-w-md">
          <div className="rounded-2xl border bg-card/80 p-8 shadow-xl backdrop-blur-xl agv-neon-card">
            <div className="mb-6 flex flex-col items-center gap-3 text-center lg:hidden">
              <img src="/agv-logo.png" alt="Universo AGV" className="h-12 w-auto agv-logo-glow" />
              <div>
                <h1 className="text-2xl font-semibold tracking-tight agv-display">CRM AGV</h1>
                <p className="text-sm text-muted-foreground">{t("pages.login.mobileSubtitle", { defaultValue: "Entre para acessar sua conta" })}</p>
              </div>
            </div>

            <div className="mb-6 hidden text-center lg:block">
              <h1 className="text-2xl font-semibold tracking-tight">{t("pages.login.title", { defaultValue: "Entrar na sua conta" })}</h1>
              <p className="mt-1 text-sm text-muted-foreground">
                {t("pages.login.subtitle", { defaultValue: "Use suas credenciais para acessar o painel." })}
              </p>
            </div>

            <form onSubmit={handleSubmit} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="email">{t("pages.login.emailLabel", { defaultValue: "Email" })}</Label>
                <div className="relative">
                  <Mail className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                  <Input
                    id="email"
                    type="email"
                    autoComplete="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    required
                    className="h-11 pl-9"
                    placeholder={t("pages.login.emailPlaceholder", { defaultValue: "voce@empresa.com" })}
                  />
                </div>
              </div>

              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <Label htmlFor="password">{t("pages.login.passwordLabel", { defaultValue: "Senha" })}</Label>
                  <button
                    type="button"
                    onClick={() => setForgotOpen(true)}
                    className="text-xs font-medium text-primary hover:underline"
                  >
                    {t("pages.login.forgotPassword", { defaultValue: "Esqueci minha senha" })}
                  </button>
                </div>
                <div className="relative">
                  <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                  <Input
                    id="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                    className="h-11 pl-9 pr-10"
                    placeholder="••••••••"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((v) => !v)}
                    className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
                    aria-label={showPassword ? t("pages.login.hidePassword", { defaultValue: "Ocultar senha" }) : t("pages.login.showPassword", { defaultValue: "Mostrar senha" })}
                  >
                    {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
              </div>

              <Button
                type="submit"
                className="h-11 w-full text-base font-medium shadow-lg shadow-primary/20"
                disabled={submitting || loading}
              >
                {submitting ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    {t("pages.login.signingIn", { defaultValue: "Entrando..." })}
                  </>
                ) : (
                  t("pages.login.signIn", { defaultValue: "Entrar" })
                )}
              </Button>
            </form>

            <p className="mt-6 text-center text-xs text-muted-foreground">
              {t("pages.login.terms", { defaultValue: "Ao entrar, você concorda com os Termos de uso e a Política de privacidade." })}
            </p>
          </div>

          <p className="mt-4 text-center text-xs text-muted-foreground">
            Universo AGV Proteção Veicular · baseado no WaCalls (open source)
          </p>
        </div>
      </div>

      <ForgotPasswordDialog open={forgotOpen} onOpenChange={setForgotOpen} />
    </div>
  );
};

export default LoginPage;
