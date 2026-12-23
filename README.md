# skills-manager

[Site e demonstração](https://danielpavone.github.io/skills-manager/) · [Baixar a última versão](https://github.com/danielpavone/skills-manager/releases/latest)

CLI em Go para selecionar skills de um catálogo local e disponibilizá-las no projeto por links simbólicos em `.agents/skills`, `.claude/skills` ou `.devin/skills`. O catálogo continua sendo a fonte de verdade: alterações feitas na origem aparecem nos projetos vinculados sem reinstalação.

## Instalação

Em macOS, Linux ou dentro do WSL2, a instalação da release mais recente pode ser iniciada com:

```sh
curl -fsSL https://github.com/danielpavone/skills-manager/releases/latest/download/install.sh | sh
```

O instalador baixa o arquivo compactado e `skills-manager_checksums.txt` por HTTPS, confere o SHA-256 antes de extrair e só substitui o binário depois da verificação. Para uma instalação manual, baixe ambos os arquivos da release, confira o checksum com `sha256sum` ou `shasum` e extraia o arquivo compatível com seu sistema.

O instalador aceita `SKILLS_MANAGER_REPO`, `SKILLS_MANAGER_VERSION`, `SKILLS_MANAGER_INSTALL_DIR` e `SKILLS_MANAGER_DOWNLOAD_BASE_URL` para releases alternativas. A URL-base deve ser HTTPS fora dos testes.

## Consulta rápida

Use `skills-manager --help` para ver os comandos. Com um catálogo configurado, consulte os vínculos na raiz de qualquer projeto sem abrir a interface ou escrever arquivos.

```sh
skills-manager status
skills-manager status --json
```

A consulta inclui uma entrada por skill do catálogo ativo. O JSON é uma lista com `skill` (nome e caminho de origem), `link_path`, `state` e `actual_target`. Os estados são `installed`, `absent`, `broken`, `wrong_target` e `conflict`. Uma consulta bem-sucedida retorna zero mesmo quando há conflitos. Sem catálogo, o comando retorna 1 e orienta a configuração pela saída de erro.

## Configuração inicial

Informe a raiz do repositório de skills com `config set` ou escolha a pasta na TUI, como descrito em [Escolher o catálogo na TUI](#escolher-o-catálogo-na-tui). Cada skill deve ser uma pasta contendo um `SKILL.md` legível:

```text
~/skills-repository/
└── .agents/skills/
    ├── code-review/SKILL.md
    └── tdd/SKILL.md
```

Sem opções adicionais, a CLI procura o catálogo em `<repositório>/.agents/skills` e instala os links em `<projeto>/.agents/skills`:

```sh
skills-manager config set ~/skills-repository
```

Use `--target` no setup para escolher outra convenção. Um destino fica ativo por vez:

| Opção | Catálogo procurado a partir da raiz | Destino no projeto |
| --- | --- | --- |
| omitida ou `--target .agents` | `.agents/skills` | `.agents/skills` |
| `--target .claude` | `.claude/skills` | `.claude/skills` |
| `--target .devin` | `.devin/skills` | `.devin/skills` |

```sh
skills-manager config set ~/skills-repository --target .claude
skills-manager config set ~/skills-repository --target .devin
```

Também é possível informar diretamente uma pasta que já contenha as skills. Nesse caso, o caminho é usado como catálogo, enquanto `--target` continua definindo onde os links serão instalados no projeto:

```sh
skills-manager config set ~/skills-repository/catalog --target .claude
```

Consulte a configuração ativa com:

```sh
skills-manager config show
```

Exemplo de saída:

```text
catálogo: /Users/alice/skills-repository/.claude/skills
destino: .claude/skills
```

Configurações criadas por versões anteriores, sem um destino salvo, continuam procurando e instalando em `.agents/skills`.

### Tutorial interativo de primeiro uso

Na primeira execução, se ainda não houver configuração salva, `skills-manager` abre automaticamente um **tutorial interativo** guiado antes da escolha do catálogo. Ele oferece uma simulação segura (sem alterar arquivos reais) para praticar navegação, seleção, filtro e revisão de skills.

Para ir direto à escolha do catálogo, pressione `s` para pular o tutorial. Depois de configurado, você pode reabrir o tutorial interativo a qualquer momento pressionando `?` na lista de skills.

### Escolher o catálogo na TUI

Após concluir ou pular o tutorial na primeira execução, se ainda não houver configuração, `skills-manager` abre um navegador de pastas na sua pasta pessoal em vez de falhar com `config_missing`. Depois de salvar, a lista de skills do projeto abre normalmente. Na lista, pressione `c` para abrir o mesmo navegador e trocar de catálogo. Ele começa na raiz do catálogo ativo.

Navegue até a raiz do repositório de skills e pressione `s`. O navegador procura o catálogo em `<raiz>/<diretório>/skills`. Ele tenta primeiro o destino ativo, ou `.agents` na primeira execução, e depois `.agents`, `.claude` e `.devin`, nessa ordem. O diretório encontrado passa a ser o destino no projeto. Se a pasta não tiver catálogo, o erro aparece no próprio navegador e você pode escolher outra pasta.

Pastas que contêm um catálogo aparecem com `[catálogo .agents]`, por exemplo. Quando a pasta exibida já é um repositório reconhecido, o cabeçalho mostra `✓ catálogo em .agents/skills`.

| Tecla | Ação |
| --- | --- |
| `↑`/`↓`, `j`/`k` | percorrer as pastas |
| `enter`, `→`, `l` | entrar na pasta destacada |
| `←`, `h`, `backspace` | subir para a pasta pai |
| `s` | usar a pasta exibida como raiz do catálogo |
| `/` | pesquisar pelo nome |
| `.` | mostrar ou esconder pastas ocultas |
| `~` | ir para a pasta pessoal |
| `o` | abrir a janela de seleção de pastas do sistema |
| `esc` | limpar a pesquisa; fechar o navegador sem alterações |
| `ctrl+c` | sair |

A tecla `o` só aparece quando a janela do sistema está disponível. No macOS, ela usa `osascript` e fica indisponível em sessões SSH. No Linux, ela usa `zenity` e exige `DISPLAY` ou `WAYLAND_DISPLAY`. A pasta escolhida na janela é salva como se você pressionasse `s`. Enquanto a janela está aberta, `esc` a cancela.

Ao trocar de catálogo, a lista do projeto é recarregada e as marcações ainda não aplicadas são descartadas. A linha de status mostra o catálogo e o destino salvos, e o subtítulo da lista mostra a raiz do catálogo ativo.

## Adicionando skills ao catálogo com o skills.sh

O comando `add` requer Node.js 22.20 ou superior com `npx` no `PATH`.

```sh
skills-manager add owner/repo --skill nome-da-skill
skills-manager add ./minha-fonte --skill primeira segunda
skills-manager add ./minha-fonte --skill '*'
skills-manager add owner/repo --list
```

Caminhos locais relativos partem do diretório onde você executa `skills-manager`, e `~/` aponta para o seu diretório pessoal. A instalação roda com `-y` na raiz do repositório central, onde o skills.sh grava `skills-lock.json`. Escolha os nomes com `--skill` ou use `--skill '*'` para instalar todas as skills da fonte. O resumo lista as skills novas no catálogo. Use a TUI para vinculá-las ao projeto.

Por padrão, o CLI e a TUI instalam para Codex, Claude Code e Devin nas pastas `.agents/skills`, `.claude/skills` e `.devin/skills` da raiz central. Use `--agent` para restringir os agentes, por exemplo `--agent claude-code`. O agente da pasta do catálogo é sempre incluído (`.agents` → `codex`, `.claude` → `claude-code`, `.devin` → `devin`), para que a skill chegue ao catálogo. O resumo compara as skills no diretório configurado como catálogo.

Use `-l` ou `--list` para listar e receber o código de saída do skills.sh. A listagem explícita descarta seletores `-s` ou `--skill` incompletos e mantém as demais opções na ordem original. Sem uma opção de listagem explícita e sem um nome em `-s` ou `--skill`, `add` lista as skills disponíveis, orienta como instalar e retorna código `2`. Se o nome começar com hífen, use a forma `--skill=<nome>`.

Na TUI, pressione `a` na lista de skills para informar a fonte, por exemplo `owner/repo`. As skills disponíveis aparecem numa lista própria, onde `space` marca, `/` pesquisa e `[no catálogo]` indica as que já existem. `enter` instala as marcadas com as mesmas regras do comando `add`, e `esc` volta sem alterações. Ao terminar, a lista do projeto é recarregada com as seleções preservadas e uma linha de status informa as skills adicionadas ou o erro.

O comando recusa `-g`, `--global`, `--all` e o curinga `'*'` em `--agent` ou `-a`. O catálogo precisa seguir a estrutura `<raiz>/<.agents|.claude|.devin>/skills`. Se a configuração aponta para uma pasta de catálogo direto, use `skills-manager config set <raiz>` com o `--target` correspondente, quando necessário.

## Gerenciando as skills do projeto

Na raiz do projeto, execute `skills-manager` para abrir a TUI. A confirmação cria os links no destino configurado; links corretos são preservados, conflitos não são sobrescritos e a remoção exclui somente o vínculo local.

```sh
cd ~/projects/my-project
skills-manager
```

Atalhos principais:

| Tecla | Ação |
| --- | --- |
| `/` | pesquisar pelo nome |
| `↑`/`↓`, `j`/`k` | percorrer a lista |
| `space` | selecionar ou desmarcar |
| `+` / `-` | marcar ou desmarcar todas as skills editáveis do filtro, em todas as páginas |
| `u` | restaurar a seleção do projeto inteiro, inclusive fora do filtro, antes de aplicar |
| `a` | adicionar skill do skills.sh ao catálogo |
| `c` | escolher ou trocar o catálogo |
| `?` | abrir o tutorial interativo |
| `enter` | aplicar a pesquisa; abrir ou concluir a confirmação; voltar às skills após aplicar |
| `y` | aplicar alterações |
| `esc` | cancelar ou limpar a pesquisa; voltar ou cancelar a operação |
| `q`, `ctrl+c` | sair |

Sem filtro, `+` e `-` atuam no catálogo inteiro. O cabeçalho mostra quantas instalações e remoções estão pendentes. Na confirmação e no resultado, use `↑`/`↓` ou `j`/`k` para rolar listas longas.

Durante a pesquisa, `enter` aplica o filtro e retorna à navegação. Depois de selecionar uma skill filtrada, pressione `esc` para limpar a pesquisa e voltar à lista completa; as seleções já feitas são preservadas.

`--version` exibe a versão compilada. A CLI retorna `0` em sucesso ou cancelamento explícito, `1` quando há falha de configuração ou operação e `2` para uso inválido.

## Compatibilidade

As releases incluem Linux e macOS em `amd64` e `arm64`, usando arquivos `tar.gz`. No Windows, o ambiente oficialmente suportado é o WSL2: abra uma distribuição Linux, execute nela o comando de instalação e use a CLI no mesmo ambiente.

Para manter o comportamento esperado dos links simbólicos, prefira armazenar o catálogo e os projetos no filesystem Linux do WSL2, como em `~/projects`. Caminhos montados em `/mnt/c` podem não ser interoperáveis com ferramentas executadas diretamente no Windows. PowerShell, Command Prompt e binários `.exe` não são suportados.

## Desenvolvimento

Requer Go 1.25 ou superior. Testes, integração e cenários de filesystem controlados executam com:

```sh
go test ./...
```

Os fixtures do instalador podem ser executados separadamente em sistemas POSIX:

```sh
sh scripts/install_test.sh
```

O workflow de CI executa os testes em runners Linux e macOS. Na `main`, o **Release Please** abre e atualiza automaticamente um Release PR com o `CHANGELOG.md` a partir dos commits convencionais; ao fazer merge desse PR (ou ao enviar uma tag `v*` manualmente), o GoReleaser compila e anexa os binários, checksums e o instalador Linux/macOS (reutilizado no WSL2).

## Página de divulgação

O GitHub Pages publica a pasta `docs/` da `main`. Não há etapa de build. Para testar a demonstração com Node.js 22 ou superior, execute `node --test scripts/demo.test.mjs`. Para visualizar a página, execute `python3 -m http.server --directory docs 8080` e abra [localhost:8080](http://localhost:8080).
