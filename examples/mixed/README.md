# Go back end, Node front end, one theme

A small web app. Go renders the page ([views/orders.gohtml](views/orders.gohtml)), and the form on it is a React component ([web/src/NewOrder.jsx](web/src/NewOrder.jsx)). Both use the theme in [web/tailwind.config.js](web/tailwind.config.js) and link one stylesheet, `static/app.css`. The front end has no Tailwind, PostCSS or autoprefixer of its own.

## Run it

You need Go, and Node for the React part. In this folder:

    cd web
    npm install
    npm run build
    cd ..
    go run .

Then open http://localhost:8080.

## Change it

After changing the theme, or a class name on either side, build the stylesheet again:

    go generate

This runs the line at the top of [main.go](main.go):

    go4wind -frontend web -o static/app.css

To work on the app, keep two commands running: `npm run dev` in `web`, which rebuilds the script on every save, and in this folder the same for the stylesheet:

    go run github.com/gav4you/go4wind/cmd/go4wind -frontend web -o static/app.css -watch
