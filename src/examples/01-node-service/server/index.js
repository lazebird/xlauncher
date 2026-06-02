const http = require('http');
const server = http.createServer((req, res) => {
    if (req.url === '/health') {
        res.writeHead(200);
        res.end('ok');
        return;
    }
    res.writeHead(200);
    res.end('Hello from Node.js\n');
});
server.listen(4101, () => {
    console.log('Node.js running on :4101');
});
