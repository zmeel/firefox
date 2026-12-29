// Verbindt de knoppen met de passkey-functie van je browser.
"use strict";

async function post(path, body) {
  const response = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return response;
}

async function login() {
  const question = await (await post("/gateway/passkey/login/begin")).json();
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(question.publicKey);
  const answer = await navigator.credentials.get({ publicKey });
  await post("/gateway/passkey/login/finish", answer.toJSON());
}

async function register() {
  const question = await (await post("/gateway/passkey/register/begin")).json();
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(question.publicKey);
  const answer = await navigator.credentials.create({ publicKey });
  await post("/gateway/passkey/register/finish", answer.toJSON());
}

function explain(error) {
  if (error.name === "NotAllowedError") {
    return "Geannuleerd of te lang gewacht. Probeer het opnieuw.";
  }
  if (error.name === "InvalidStateError") {
    return "Dit apparaat heeft al een passkey.";
  }
  return error.message;
}

// De knop staat uit in de pagina en gaat pas aan als dit script klaar is.
function connectButton(id, action, nextPage) {
  const button = document.getElementById(id);
  if (!button) return;
  button.disabled = false;
  button.addEventListener("click", async () => {
    button.disabled = true;
    try {
      await action();
      location.assign(nextPage);
    } catch (error) {
      document.getElementById("message").textContent = explain(error);
      button.disabled = false;
    }
  });
}

connectButton("login", login, "/");
connectButton("confirm", login, "/gateway/passkeys");
connectButton("register", register, "/");
