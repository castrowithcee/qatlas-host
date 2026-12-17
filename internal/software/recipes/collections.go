package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// WebHostName is the name of the collection Web host.
const WebHostName = "web-host"

// WebHost sets up a host for web apps: the reverse proxy of the person's choice comes with its settings from the
// recipe, then in this order Docker, the proxy and fail2ban.
func WebHost() recipe.Collection {
	return recipe.Collection{
		Name:  WebHostName,
		Title: recipe.Text{EN: "Web host", DE: "Web-Host"},
		Summary: recipe.Text{
			EN: "Docker, a reverse proxy of your choice (Traefik or Caddy) and fail2ban in one go, in this order. Tools that are already there are taken over, not replaced.",
			DE: "Docker, ein Reverse-Proxy nach Wahl (Traefik oder Caddy) und fail2ban in einem Zug, in dieser Reihenfolge. Vorhandene Werkzeuge werden übernommen, nicht ausgetauscht.",
		},
		Slots: []recipe.Slot{
			{Recipes: []string{DockerRecipeName}},
			{Key: "proxy", Recipes: []string{recipe.TraefikRecipeName, recipe.CaddyRecipeName},
				Label: recipe.Text{EN: "Reverse proxy", DE: "Reverse-Proxy"},
				Help: recipe.Text{
					EN: "The proxy sends each domain to one of your apps over HTTPS. Traefik and Caddy do the same and use the same ports 80 and 443, so only one is set up. Its settings are asked next.",
					DE: "Der Proxy leitet jede Domain per HTTPS zu einer deiner Apps. Traefik und Caddy leisten dasselbe und brauchen dieselben Ports 80 und 443, deshalb wird nur einer eingerichtet. Seine Einstellungen werden danach abgefragt."}},
			{Recipes: []string{Fail2banRecipeName}},
		},
	}
}

// Collections returns the collections of this build, checked against the recipes of Default.
func Collections() *recipe.Collections {
	c, err := recipe.NewCollections(Default(), WebHost())
	if err != nil {
		panic(err)
	}
	return c
}
